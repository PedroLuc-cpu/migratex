package studio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
)

// A coluna de sistema oid tem attnum -2 nas versões anteriores à 12.
// A busca textual é apenas um indício. Ela não cobre SQL dinâmico ou clientes.
const tabelasOids = `SELECT c.oid,quote_ident(n.nspname)||'.'||quote_ident(c.relname) AS nome
FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
WHERE c.relhasoids AND n.nspname NOT LIKE 'pg!_%' ESCAPE '!' AND n.nspname<>'information_schema'`
const consultaOids = `, ARRAY(SELECT nome FROM (` + tabelasOids + `) t ORDER BY nome COLLATE "C") AS oids,
ARRAY(SELECT DISTINCT t.nome||' - '||pg_describe_object(d.classid,d.objid,d.objsubid)
FROM (` + tabelasOids + `) t JOIN pg_depend d ON d.refclassid='pg_class'::regclass AND d.refobjid=t.oid AND d.refobjsubid=-2
UNION SELECT t.nome||' - heranca ou objeto especial' FROM (` + tabelasOids + `) t JOIN pg_class c ON c.oid=t.oid
WHERE c.relkind<>'r' OR EXISTS(SELECT 1 FROM pg_inherits WHERE inhrelid=t.oid OR inhparent=t.oid)
OR EXISTS(SELECT 1 FROM pg_depend WHERE classid='pg_class'::regclass AND objid=t.oid AND deptype='e')
ORDER BY 1) AS dependencias,
ARRAY(SELECT quote_ident(r.nspname)||'.'||quote_ident(r.proname)||'('||oidvectortypes(p.proargtypes)||')'
FROM rot r JOIN pg_proc p ON p.oid=r.oid WHERE p.prosrc ~* '\moid\M' ORDER BY 1) AS indicios`

type CorrecaoOids struct {
	Tabelas, Dependencias, Indicios []string
}

func podePreparar(b Backup, o, d perfil, r RelatorioRiscos, f ferramentas) bool {
	switch b.Formato {
	case "SQL", "custom", "tar", "directory":
	default:
		return false
	}
	if len(o.Oids) == 0 || len(o.Dependencias) > 0 || !f.exportar || !f.restaurar || !f.psql || o.Numero < 90300 || o.Numero >= 120000 || d.Numero < 170000 || d.Numero >= 200000 {
		return false
	}
	encontrado := false
	for _, v := range r.Verificacoes {
		switch v.Resultado {
		case u.Compativel, u.Aviso, u.Manual:
		case u.Incompativel:
			if v.Item != "WITH OIDS" {
				return false
			}
			encontrado = true
		default:
			return false
		}
	}
	return encontrado
}

// Sem CASCADE. Nenhum texto do frontend participa do comando.
const removerOids = `BEGIN;
SET LOCAL search_path=pg_catalog;
SET LOCAL lock_timeout='5s';
DO $mx$ DECLARE t record; BEGIN
FOR t IN SELECT nome FROM (` + tabelasOids + `) alvos ORDER BY nome COLLATE "C" LOOP
EXECUTE 'ALTER TABLE ONLY '||t.nome||' SET WITHOUT OIDS';
END LOOP;
END $mx$;
COMMIT;`

func prepararSemOids(ctx context.Context, o, d ambiente, f fonte, p PlanoBackup, avisar func(string), ensaio *PlanoBackup) error {
	if len(p.Oids) == 0 || f.Categoria != "Lógico" || p.SHA256 == "" {
		return errors.New("plano de preparação incompleto")
	}
	avisar("Criando cópia descartável da origem")
	return o.temporario(ctx, p.BytesBanco, func(tmp ambiente) error {
		soma, e := tmp.enviar(ctx, f, avisar)
		if e != nil || soma != p.SHA256 {
			return errors.New("cópia de preparação divergente do backup")
		}
		if ensaio != nil {
			avisar("Verificando indícios de OIDs nos comandos COPY")
			msg, err := tmp.indiciosCopia(ctx, f.Formato)
			if err != nil {
				return err
			}
			avisar(msg)
			ensaio.Simulacao = append(ensaio.Simulacao, msg)
		}
		if e = tmp.inicializar(ctx); e != nil {
			return e
		}
		if e = tmp.carregar(ctx, f, avisar); e != nil {
			return e
		}
		antes, e := tmp.consultarPerfil(ctx, "analise", p.VersaoOrigem, false)
		if e != nil || !slices.Equal(antes.Oids, p.Oids) || len(antes.Dependencias) > 0 {
			return errors.New("tabelas ou dependências da cópia divergentes. Refaça a análise")
		}
		avisar("Removendo OIDs somente na cópia descartável")
		if _, e = tmp.executar(ctx, "psql", "-XqAt", "-h", "/tmp", "-d", "analise", "-v", "ON_ERROR_STOP=1", "-c", removerOids); e != nil {
			return errors.New("correção recusada. Verifique dependências e permissões das tabelas")
		}
		depois, e := tmp.consultarPerfil(ctx, "analise", p.VersaoOrigem, false)
		if e != nil || len(depois.Oids) > 0 || antes.Relacoes != depois.Relacoes || antes.Invalidos != depois.Invalidos {
			return errors.New("catálogo divergente após preparação")
		}
		return reexportar(ctx, tmp, d, "analise", d.pasta()+"/backup", avisar)
	})
}

// Retém somente o início de cada linha. Mesmo um campo de vários GiB não
// precisa ser materializado. O texto de COPY não comprova identidade histórica.
type sinaisCopia struct {
	linha   []byte
	padrao  *regexp.Regexp
	comOids int
	ctx     context.Context
}

func (s *sinaisCopia) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		if e := s.ctx.Err(); e != nil {
			return n - len(p), e
		}
		parte, resto, fim := bytes.Cut(p, []byte{'\n'})
		s.linha = append(s.linha, parte[:min(len(parte), 8192-len(s.linha))]...)
		if fim {
			if s.padrao.Match(s.linha) {
				s.comOids++
			}
			s.linha = s.linha[:0]
		}
		p = resto
	}
	return n, nil
}
func detectarCopia(ctx context.Context) *sinaisCopia {
	return &sinaisCopia{ctx: ctx, padrao: regexp.MustCompile(`(?i)^COPY[ \t]+.+[ \t]+WITH[ \t]+OIDS[ \t]+FROM[ \t]+stdin;\s*$`)}
}
func (a ambiente) indiciosCopia(ctx context.Context, formato string) (string, error) {
	s := detectarCopia(ctx)
	caminho := a.pasta() + "/backup"
	var e error
	if formato == "SQL" {
		if a.local == nil {
			e = a.executarFluxo(ctx, nil, s, "cat", caminho)
		} else if arq, err := os.Open(filepath.Clean(caminho)); err != nil {
			e = err
		} else {
			defer arq.Close()
			_, e = io.Copy(s, arq)
		}
	} else {
		e = a.executarFluxo(ctx, nil, s, "pg_restore", "--data-only", "--file=-", caminho)
	}
	if e != nil {
		return "", errors.New("não foi possível verificar os comandos COPY da cópia")
	}
	if s.comOids == 0 {
		return "Nenhum COPY WITH OIDS identificado. OIDs restaurados podem ter sido gerados novamente.", nil
	}
	return fmt.Sprintf("%d indícios de COPY WITH OIDS no backup. Valores de sistema serão descartados. Revise a necessidade de preservação em coluna explícita.", s.comOids), nil
}
