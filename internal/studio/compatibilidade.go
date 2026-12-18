package studio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
)

type RelatorioRiscos struct {
	Estrategia                                          *Recomendacao
	Workspace, Analise, Origem, Destino, SHA256, Estado string
	Data                                                time.Time
	Verificacoes                                        []u.Verificacao
}

type extensao struct {
	Nome, Versao string
	Requer       []string
	Rota         string
}
type perfil struct {
	Versao, Encoding, Collation, Ctype                                                                                             string
	Numero, Bancos, Invalidos, NaoValidadas, Relacoes, Rotinas, Tipos, Triggers, Espacos, Operadores, Externas, Regras, Collations int
	Replica, Preload                                                                                                               bool
	Bibliotecas, Dependencias, Indicios, Papeis, Oids, Exemplos                                                                    []string
	Instaladas, Disponiveis                                                                                                        []extensao
}

// Os fragmentos opcionais são constantes locais. Nenhum identificador do dump
// participa da construção da consulta. Compatível com os catálogos da série 9.3.
const consultaPerfil = `
WITH esquemas AS (SELECT oid FROM pg_namespace WHERE nspname NOT LIKE 'pg!_%' ESCAPE '!' AND nspname <> 'information_schema'),
rel AS (SELECT oid FROM pg_class WHERE relnamespace IN (SELECT oid FROM esquemas)),
rot AS (SELECT p.oid,p.proname,n.nspname,l.lanname FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace JOIN pg_language l ON l.oid=p.prolang WHERE n.oid IN (SELECT oid FROM esquemas))
SELECT row_to_json(x) FROM (SELECT
current_setting('server_version') AS versao,current_setting('server_version_num')::int AS numero,
pg_encoding_to_char(encoding) AS encoding,datcollate AS collation,datctype AS ctype,
pg_is_in_recovery() AS replica,COALESCE((SELECT setting<>'' FROM pg_settings WHERE name='shared_preload_libraries'),true) AS preload,
(SELECT count(*) FROM pg_database WHERE NOT datistemplate) AS bancos,
(SELECT count(*) FROM rel) AS relacoes,
(SELECT count(*) FROM rot) AS rotinas,
ARRAY(SELECT coalesce(e.extname::text,'sem extensao')||' - '||count(*) FROM rot p LEFT JOIN pg_depend dep ON dep.classid='pg_proc'::regclass AND dep.objid=p.oid AND dep.deptype='e' AND dep.refclassid='pg_extension'::regclass LEFT JOIN pg_extension e ON e.oid=dep.refobjid WHERE lanname='c' GROUP BY e.extname ORDER BY 1) AS bibliotecas,
ARRAY(SELECT quote_ident(nspname)||'.'||quote_ident(proname) FROM rot ORDER BY 1 LIMIT 10) AS exemplos,
(SELECT count(*) FROM rot WHERE lanname='c') AS externas,
(SELECT count(*) FROM pg_type WHERE typnamespace IN (SELECT oid FROM esquemas) AND typrelid=0 AND typelem=0) AS tipos,
(SELECT count(*) FROM pg_operator WHERE oprnamespace IN (SELECT oid FROM esquemas)) AS operadores,
(SELECT count(*) FROM pg_collation WHERE collnamespace IN (SELECT oid FROM esquemas)) AS collations,
(SELECT count(*) FROM pg_trigger WHERE NOT tgisinternal AND tgrelid IN (SELECT oid FROM rel)) AS triggers,
(SELECT count(*) FROM pg_rewrite WHERE ev_class IN (SELECT oid FROM rel)) AS regras,
(SELECT count(*) FROM pg_index WHERE NOT indisvalid AND indrelid IN (SELECT oid FROM rel)) AS invalidos,
(SELECT count(*) FROM pg_constraint WHERE NOT convalidated AND connamespace IN (SELECT oid FROM esquemas)) AS naovalidadas,
(SELECT count(*) FROM pg_tablespace WHERE spcname NOT IN ('pg_default','pg_global')) AS espacos,
ARRAY(SELECT rolname FROM pg_roles WHERE rolname NOT LIKE 'pg!_%' ESCAPE '!' ORDER BY 1 LIMIT 1001) AS papeis,
(SELECT json_agg(e) FROM (SELECT extname AS nome,extversion AS versao FROM pg_extension ORDER BY 1 LIMIT 1001) e) AS instaladas
%s FROM pg_database WHERE datname=current_database()) x`

func (r Referencia) perfil(ctx context.Context, banco, versao string, destino bool) (perfil, error) {
	p, e := r.lerPerfil(ctx, banco, versao, destino)
	if e != nil && aguardarLeitura(ctx) {
		return r.lerPerfil(ctx, banco, versao, destino)
	}
	return p, e
}
func (r Referencia) lerPerfil(ctx context.Context, banco, versao string, destino bool) (perfil, error) {
	var p perfil
	a, ativo, e := r.localizar(ctx)
	if e != nil || !ativo {
		return p, errors.New("ambiente ausente ou parado. Verifique o runtime e inicie o ambiente")
	}
	return a.consultarPerfil(ctx, banco, versao, destino)
}
func (a ambiente) consultarPerfil(ctx context.Context, banco, versao string, destino bool) (perfil, error) {
	var p perfil
	extra := ""
	if destino {
		extra = `, (SELECT json_agg(v) FROM (SELECT name AS nome,v.version AS versao,requires AS requer,(SELECT path FROM pg_extension_update_paths(v.name) WHERE source=v.version AND target=e.default_version) AS rota FROM pg_available_extension_versions v JOIN pg_available_extensions e USING(name) ORDER BY 1,2 LIMIT 5001) v) AS disponiveis`
	} else if strings.HasPrefix(versao, "9.") || Serie(versao) == "10" || Serie(versao) == "11" {
		extra = consultaOids
	}
	sql := strings.Replace(consultaPerfil, "%s", extra, 1)
	dados, e := a.executar(ctx, "psql", "-XqAt", "-h", "/tmp", "-d", banco, "-v", "ON_ERROR_STOP=1", "-c", "BEGIN READ ONLY; SET LOCAL search_path=pg_catalog; SET LOCAL statement_timeout=20000; "+sql)
	if e != nil {
		return perfil{}, errors.New("falha ao consultar o catálogo com psql")
	}
	if len(dados) >= 4<<20 || json.Unmarshal(dados, &p) != nil || p.Numero == 0 {
		return perfil{}, errors.New("resposta do catálogo inválida ou superior ao limite de 4 MiB")
	}
	if strings.Split(p.Versao, " ")[0] != versao {
		return perfil{}, errors.New("versão divergente do ambiente registrado")
	}
	if len(p.Papeis) > 1000 || len(p.Instaladas) > 1000 || len(p.Disponiveis) > 5000 {
		return perfil{}, errors.New("limite de papéis ou extensões excedido")
	}
	return p, nil
}

type ParAmbientes struct {
	Origem, Destino             Referencia
	VersaoOrigem, VersaoDestino string
}

func (par ParAmbientes) Comparar(ctx context.Context, b Backup, inv Analise, avisar func(string)) (RelatorioRiscos, error) {
	ctx, fim := context.WithTimeout(ctx, time.Minute)
	defer fim()
	if par.Origem.Container == par.Destino.Container {
		return RelatorioRiscos{}, errors.New("selecione ambientes distintos")
	}
	banco := "analise"
	if b.Formato == "PGDATA" {
		banco = "postgres"
	}
	avisar("Consultando catálogo da origem")
	o, e := par.Origem.perfil(ctx, banco, par.VersaoOrigem, false)
	if e != nil {
		return RelatorioRiscos{}, fmt.Errorf("origem: %w", e)
	}
	avisar("Consultando extensões e configuração do destino")
	d, e := par.Destino.perfil(ctx, "analise", par.VersaoDestino, true)
	if e != nil {
		return RelatorioRiscos{}, fmt.Errorf("destino: %w", e)
	}
	avisar("Confrontando inventário e evidências dos ambientes")
	r := avaliarRiscos(o, d, b, inv)
	avisar("Verificando ferramentas e estratégias disponíveis")
	f, e := par.ferramentas(ctx, b.Formato == "PGDATA")
	if e != nil {
		return RelatorioRiscos{}, e
	}
	rec := resolver(b, o, d, r, f)
	r.Estrategia = &rec
	r.Origem, r.Destino = par.Origem.ID, par.Destino.ID
	return r, ctx.Err()
}

func avaliarRiscos(o, d perfil, b Backup, inv Analise) RelatorioRiscos {
	r := RelatorioRiscos{SHA256: b.SHA256, Data: time.Now().UTC(), Estado: "Compatible"}
	adicionar := func(item string, nivel u.Resultado, texto string) {
		if nivel == u.Incompativel || nivel == u.Manual && r.Estado != "Incompatible" || nivel == u.Aviso && r.Estado == "Compatible" {
			r.Estado = string(nivel)
		}
		r.Verificacoes = append(r.Verificacoes, u.Verificacao{Item: item, Resultado: nivel, Detalhe: texto})
	}
	verificar := func(item string, ok bool, nivel u.Resultado, detalhe, acao string) {
		if ok {
			adicionar(item, u.Compativel, detalhe)
		} else {
			adicionar(item, nivel, detalhe+". "+acao)
		}
	}
	verificar("Versões dos ambientes", d.Numero/10000 > o.Numero/10000, u.Incompativel, o.Versao+" → "+d.Versao, "Escolha uma série principal superior para atualizar")
	if b.Versao == "" {
		adicionar("Versão original", u.Manual, "Ausente no arquivo. Confirme a série informada manualmente")
	} else {
		verificar("Série do backup", Serie(b.Versao) == Serie(o.Versao), u.Incompativel, b.Versao+" → "+o.Versao, "Recrie a origem na série correta")
	}
	verificar("Estado dos servidores", !o.Replica && !d.Replica, u.Incompativel, fmt.Sprintf("Em recuperação · origem %t, destino %t", o.Replica, d.Replica), "Aguarde o fim da recuperação")
	if b.Formato == "PGDATA" {
		verificar("Escopo da origem", o.Bancos == 1, u.Manual, fmt.Sprintf("%d banco(s) fora dos templates", o.Bancos), "Apenas o banco postgres da cópia física foi inspecionado. Avalie os demais separadamente")
	}
	verificar("Objetos no destino", d.Relacoes+d.Rotinas+d.Tipos+d.Operadores == 0, u.Incompativel, fmt.Sprintf("%d relações, %d rotinas, %d tipos, %d operadores fora dos schemas de sistema", d.Relacoes, d.Rotinas, d.Tipos, d.Operadores), "Prepare outro destino vazio")
	for _, v := range [][3]string{{"Encoding", o.Encoding, d.Encoding}, {"LC_COLLATE", o.Collation, d.Collation}, {"LC_CTYPE", o.Ctype, d.Ctype}} {
		verificar(v[0], v[1] == v[2], u.Manual, v[1]+" → "+v[2], "Revise codificação e ordenação antes de prosseguir")
	}
	if b.Formato != "PGDATA" {
		adicionar("Origem lógica", u.Aviso, "Encoding e locale são da cópia inicializada pelo Studio. Confirme os valores do servidor original e os privilégios omitidos na restauração")
	}
	adicionar("Ordenação", u.Aviso, fmt.Sprintf("%d collations de usuário. Verifique versões de libc/ICU e teste a ordenação mesmo com locales iguais", o.Collations))
	verificar("Índices e constraints", o.Invalidos+o.NaoValidadas == 0, u.Manual, fmt.Sprintf("%d índices inválidos, %d restrições não validadas", o.Invalidos, o.NaoValidadas), "Investigue os objetos afetados")
	verificar("Tablespaces", o.Espacos == 0, u.Manual, fmt.Sprintf("%d personalizados", o.Espacos), "Revise caminhos e mapeamentos")
	verificar("Bibliotecas", o.Externas == 0 && !o.Preload, u.Manual, fmt.Sprintf("%d rotinas C, preload configurado %t", o.Externas, o.Preload)+" · "+strings.Join(o.Bibliotecas, ", "), "Confirme a presença e a ABI das bibliotecas no destino")
	if len(o.Oids) > 0 && d.Numero >= 120000 {
		adicionar("WITH OIDS", u.Incompativel, fmt.Sprintf("%d tabelas · ", len(o.Oids))+strings.Join(o.Oids[:min(20, len(o.Oids))], ", ")+" · recurso removido no PostgreSQL 12. Revise o uso dos identificadores antes de atualizar. https://www.postgresql.org/docs/12/release-12.html")
	}
	if o.Rotinas+o.Triggers+o.Tipos+o.Operadores+o.Regras > 0 {
		adicionar("Objetos SQL", u.Manual, fmt.Sprintf("%d rotinas, %d triggers, %d tipos, %d operadores, %d regras (incluindo views). Revise sintaxe e dependências nas notas das versões. Rotinas (até 10): %s", o.Rotinas, o.Triggers, o.Tipos, o.Operadores, o.Regras, strings.Join(o.Exemplos, ", ")))
	}
	papeis := slices.Clone(o.Papeis)
	permissoes := 0
	for _, obj := range inv.Objetos {
		if obj.Owner != "" && obj.Owner != "-" {
			papeis = append(papeis, obj.Owner)
		}
		switch obj.Tipo {
		case "ROLE", "USER":
			papeis = append(papeis, obj.Nome)
		case "GRANT", "REVOKE", "ACL", "DEFAULT ACL", "TABLESPACE":
			permissoes++
		}
	}
	slices.Sort(papeis)
	var faltam []string
	for _, nome := range slices.Compact(papeis) {
		if !slices.Contains(d.Papeis, nome) {
			faltam = append(faltam, nome)
		}
	}
	verificar("Papéis e proprietários", len(faltam) == 0, u.Manual, fmt.Sprintf("%d ausentes no destino", len(faltam)), "Revise até 20 nomes: "+strings.Join(faltam[:min(20, len(faltam))], ", "))
	adicionar("Inventário do arquivo", u.Aviso, fmt.Sprintf("%d entradas, %d parciais, %d não suportadas, %d sinais de permissões ou tablespaces. Confira os avisos do Analyzer e os grants originais", len(inv.Objetos), inv.Parciais, inv.NaoSuportados, permissoes))
	for _, ext := range o.Instaladas {
		var versoes []string
		var deps []string
		rota := "Nenhuma rota de atualização interna confirmada. Avalie a reinstalação lógica e as funções dependentes."
		for _, v := range d.Disponiveis {
			if v.Nome == ext.Nome {
				versoes = append(versoes, v.Versao)
				if v.Versao == ext.Versao {
					deps = v.Requer
					if v.Rota != "" {
						rota = "Rota do catálogo: " + v.Rota
					}
				}
			}
		}
		item := "Extensão · " + ext.Nome
		switch {
		case len(versoes) == 0:
			adicionar(item, u.Incompativel, ext.Versao+" · ausente no catálogo do destino. Providencie a extensão na imagem de destino")
		case !slices.Contains(versoes, ext.Versao):
			adicionar(item, u.Manual, "Origem "+ext.Versao+" · disponíveis: "+strings.Join(versoes, ", ")+". "+rota)
		default:
			detalhe := rota + " " + ext.Versao + " disponível no destino. A presença no catálogo não comprova a carga da biblioteca"
			if len(deps) > 0 {
				adicionar(item, u.Manual, detalhe+". Confira os pré-requisitos: "+strings.Join(deps, ", "))
			} else {
				adicionar(item, u.Compativel, detalhe)
			}
		}
	}
	adicionar("Limites da análise", u.Aviso, "Revise SQL dinâmico, APIs removidas, permissões efetivas e configurações externas. Nenhuma rotina de usuário foi executada e nenhum teste de upgrade foi realizado")
	return r
}
