package studio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

type Conferencia struct {
	Estado, BancoOrigem, BancoDestino               string
	BytesDestino, RegistrosOrigem, RegistrosDestino int64
	ObjetosOrigem, ObjetosDestino                   int
	Tabelas                                         []ComparacaoTabela
	Divergencias, Avisos                            []string
}
type ComparacaoTabela struct {
	Nome            string
	Origem, Destino int64
	Iguais          bool
}
type objetoValidacao struct{ Tipo, Esquema, Nome, Assinatura string }
type retrato struct {
	Objetos []objetoValidacao
	Bytes   int64
}

const leitura = "BEGIN READ ONLY; SET LOCAL search_path=pg_catalog; SET LOCAL statement_timeout=600000; SET LOCAL timezone='UTC'; SET LOCAL datestyle='ISO, YMD'; SET LOCAL extra_float_digits=3; SET LOCAL bytea_output='hex'; "

// Literais Unicode escapados evitam conversão pela página de código do psql antigo no Windows.
// Evita OIDs e objetos de sistema. Definições podem mudar de representação entre versões.
const catalogoValidacao = `
WITH n AS (SELECT oid,nspname FROM pg_namespace WHERE nspname NOT LIKE 'pg!_%' ESCAPE '!' AND nspname<>'information_schema'),
r AS (SELECT c.oid,c.relname,c.relkind,c.relowner,c.relacl,n.nspname FROM pg_class c JOIN n ON n.oid=c.relnamespace),
itens(tipo,esquema,nome,assinatura) AS (
SELECT 'schema'::text AS tipo,nspname::text AS esquema,''::text AS nome,''::text AS assinatura FROM n
UNION ALL SELECT relkind::text,nspname,relname,CASE WHEN relkind IN ('v','m') THEN md5(pg_get_viewdef(oid)) WHEN relkind='i' THEN md5(pg_get_indexdef(oid)) ELSE '' END FROM r WHERE relkind IN ('r','p','v','m','i','I','S','f')
UNION ALL SELECT 'coluna',nspname,array_to_json(ARRAY[relname::text,attname::text])::text,concat_ws(':',format_type(atttypid,atttypmod),attnotnull,md5(pg_get_expr(adbin,adrelid))) FROM r JOIN pg_attribute a ON attrelid=r.oid LEFT JOIN pg_attrdef ON adrelid=r.oid AND adnum=attnum WHERE attnum>0 AND NOT attisdropped AND relkind IN ('r','p','v','m','f')
UNION ALL SELECT U&'restri\00E7\00E3o',nspname,array_to_json(ARRAY[relname::text,conname::text])::text,md5(pg_get_constraintdef(c.oid)) FROM r JOIN pg_constraint c ON conrelid=r.oid WHERE contype<>'n'
UNION ALL SELECT 'trigger',nspname,array_to_json(ARRAY[relname::text,tgname::text])::text,md5(pg_get_triggerdef(t.oid)) FROM r JOIN pg_trigger t ON tgrelid=r.oid WHERE NOT tgisinternal
UNION ALL SELECT 'rotina',nspname,proname||'('||oidvectortypes(proargtypes)||')',md5(prosrc)||':'||format_type(prorettype,NULL) FROM pg_proc p JOIN n ON n.oid=pronamespace
UNION ALL SELECT 'tipo',nspname,typname,typtype::text FROM pg_type t JOIN n ON n.oid=typnamespace WHERE typelem=0 AND (typtype IN ('e','d','r','m') OR (typtype='c' AND EXISTS (SELECT 1 FROM pg_class WHERE oid=t.typrelid AND relkind='c')))
UNION ALL SELECT 'enum',nspname,array_to_json(ARRAY[typname::text,enumsortorder::text])::text,md5(enumlabel) FROM pg_enum JOIN pg_type t ON t.oid=enumtypid JOIN n ON n.oid=typnamespace
UNION ALL SELECT U&'extens\00E3o',nspname,extname,extversion FROM pg_extension JOIN n ON n.oid=extnamespace
UNION ALL SELECT U&'permiss\00F5es',nspname,relname,md5(pg_get_userbyid(relowner)||coalesce(relacl::text,'')) FROM r WHERE relkind IN ('r','p','v','m','S')
)
SELECT row_to_json(x) FROM (SELECT pg_database_size(current_database()) AS bytes,(SELECT json_agg(i) FROM (SELECT * FROM itens LIMIT 100001)i) AS objetos)x`

func consultarValidacao(ctx context.Context, a ambiente, banco, sql string, w io.Writer) error {
	if a.executarFluxo(ctx, nil, w, "psql", "-XqAt", "-h", "/tmp", "-d", banco, "-v", "ON_ERROR_STOP=1", "-c", leitura+sql) != nil {
		return errors.New("falha na leitura de validação. Confira permissões, tipos, espaço temporário e tempo limite")
	}
	return nil
}
func (a ambiente) retrato(ctx context.Context, banco string) (retrato, error) {
	var r retrato
	buf := &limite{max: 32 << 20}
	if err := consultarValidacao(ctx, a, banco, catalogoValidacao, buf); err != nil {
		return r, err
	}
	if buf.Len() >= buf.max || json.Unmarshal(buf.Bytes(), &r) != nil || len(r.Objetos) > 100000 || r.Bytes <= 0 {
		return r, errors.New("inventário inválido ou acima de 100 mil objetos ou 32 MiB")
	}
	for _, obj := range r.Objetos {
		if obj.Tipo == "" || obj.Esquema == "" {
			return r, errors.New("metadados incompletos no catálogo")
		}
	}
	return r, nil
}

type resumoLinhas struct {
	hash.Hash
	total int64
}

func (r *resumoLinhas) Write(b []byte) (int, error) {
	r.total += int64(bytes.Count(b, []byte{'\n'}))
	return r.Hash.Write(b)
}
func (a ambiente) linhas(ctx context.Context, banco, tabela string) (resumoLinhas, error) {
	r := resumoLinhas{Hash: sha256.New()}
	// JSON de uma linha por registro. A ordenação binária preserva duplicatas e dispensa PK.
	e := consultarValidacao(ctx, a, banco, "SELECT row_to_json(t)::text COLLATE \"C\" FROM ONLY "+tabela+" AS t ORDER BY 1", &r)
	return r, e
}
func chave(o objetoValidacao) string {
	return o.Tipo + " " + pgx.Identifier{o.Esquema, o.Nome}.Sanitize()
}
func (c *Conferencia) comparar(o, d retrato) []string {
	c.BytesDestino = d.Bytes
	c.ObjetosOrigem = len(o.Objetos)
	c.ObjetosDestino = len(d.Objetos)
	m := map[string]string{}
	for _, x := range d.Objetos {
		m[chave(x)] = x.Assinatura
	}
	var tabelas []string
	for _, x := range o.Objetos {
		k := chave(x)
		v, ok := m[k]
		delete(m, k)
		if !ok {
			c.Divergencias = append(c.Divergencias, "Ausente no destino · "+k)
			continue
		}
		if v != x.Assinatura {
			if x.Tipo == "permissões" || x.Tipo == "extensão" {
				c.Avisos = append(c.Avisos, "Revisar "+k)
			} else {
				c.Divergencias = append(c.Divergencias, "Definição diferente · "+k)
			}
		}
		if x.Tipo == "r" {
			tabelas = append(tabelas, pgx.Identifier{x.Esquema, x.Nome}.Sanitize())
		}
		if x.Tipo == "f" {
			c.Avisos = append(c.Avisos, "Dados externos não lidos · "+k)
		}
	}
	for k := range m {
		c.Divergencias = append(c.Divergencias, "Somente no destino · "+k)
	}
	slices.Sort(c.Divergencias)
	slices.Sort(tabelas)
	return tabelas
}

func (par ParAmbientes) ValidarResultado(ctx context.Context, p PlanoBackup, avisar func(string)) (Conferencia, error) {
	c := Conferencia{BancoOrigem: "analise", BancoDestino: "analise", Estado: "Failed"}
	if p.Formato == "PGDATA" {
		c.BancoOrigem = "postgres"
	}
	if p.Estrategia == "physical" {
		c.BancoDestino = "postgres"
	}
	if p.Origem != par.Origem.ID || p.Destino != par.Destino.ID || p.Aprovado == nil || par.Origem.Container == par.Destino.Container {
		return c, errors.New("ambientes divergentes do plano")
	}
	avisar("Verificando versões, papéis e integridade do catálogo")
	po, e := par.Origem.perfil(ctx, c.BancoOrigem, par.VersaoOrigem, false)
	if e != nil {
		return c, e
	}
	pd, e := par.Destino.perfil(ctx, c.BancoDestino, par.VersaoDestino, true)
	if e != nil {
		return c, e
	}
	if po.Versao != p.VersaoOrigem || pd.Versao != p.VersaoDestino {
		return c, errors.New("versões divergentes do plano")
	}
	if pd.Replica || pd.Invalidos > 0 || pd.NaoValidadas > 0 {
		c.Divergencias = append(c.Divergencias, fmt.Sprintf("Destino em recuperação: %t · índices inválidos: %d · restrições sem validação: %d", pd.Replica, pd.Invalidos, pd.NaoValidadas))
	}
	if !slices.Equal(po.Papeis, pd.Papeis) || po.Encoding != pd.Encoding || po.Collation != pd.Collation || po.Ctype != pd.Ctype {
		c.Avisos = append(c.Avisos, "Papéis, encoding ou locale divergentes")
	}
	o, ativo, e := par.Origem.localizar(ctx)
	if e != nil || !ativo {
		return c, errors.New("origem indisponível")
	}
	d, ativo, e := par.Destino.localizar(ctx)
	if e != nil || !ativo {
		return c, errors.New("destino indisponível")
	}
	avisar("Comparando objetos de usuário")
	ro, e := o.retrato(ctx, c.BancoOrigem)
	if e != nil {
		return c, e
	}
	rd, e := d.retrato(ctx, c.BancoDestino)
	if e != nil {
		return c, e
	}
	tabelas := c.comparar(ro, rd)
	if len(c.Divergencias) == 0 {
		avisar("Conferindo sequências e referências do destino")
		for _, obj := range rd.Objetos {
			if obj.Tipo != "S" {
				continue
			}
			nome := pgx.Identifier{obj.Esquema, obj.Nome}.Sanitize()
			sql := "SELECT last_value,is_called FROM " + nome
			var antes, depois bytes.Buffer
			if consultarValidacao(ctx, o, c.BancoOrigem, sql, &antes) != nil || consultarValidacao(ctx, d, c.BancoDestino, sql, &depois) != nil {
				return c, errors.New("falha ao conferir sequência")
			}
			if !bytes.Equal(antes.Bytes(), depois.Bytes()) {
				c.Divergencias = append(c.Divergencias, "Valor da sequência diferente · "+nome)
			}
		}
		if e := c.conferirReferencias(ctx, d); e != nil {
			return c, e
		}
	} else {
		c.Avisos = append(c.Avisos, "Verificação de sequências e referências suspensa por divergências estruturais.")
	}

	for i, n := range tabelas {
		if i%max(1, len(tabelas)/50) == 0 {
			avisar(fmt.Sprintf("Comparando conteúdo · tabela %d de %d", i+1, len(tabelas)))
		}
		a, e := o.linhas(ctx, c.BancoOrigem, n)
		if e != nil {
			return c, e
		}
		b, e := d.linhas(ctx, c.BancoDestino, n)
		if e != nil {
			return c, e
		}
		iguais := a.total == b.total && bytes.Equal(a.Sum(nil), b.Sum(nil))
		c.Tabelas = append(c.Tabelas, ComparacaoTabela{n, a.total, b.total, iguais})
		c.RegistrosOrigem += a.total
		c.RegistrosDestino += b.total
		if !iguais {
			c.Divergencias = append(c.Divergencias, "Conteúdo diferente · "+n)
		}
	}
	c.Avisos = append(c.Avisos, "Escopo de um banco. Confira objetos globais, large objects, permissões efetivas e dependências externas. A comparação textual pode refletir diferenças de representação entre versões.")
	if len(c.Divergencias) == 0 {
		c.Estado = "CompletedWithWarnings"
	}
	return c, nil
}

// Cria exclusivamente um arquivo novo. A verificação lê o fluxo completo no destino.
func (r Referencia) ExportarResultado(ctx context.Context, banco, caminho string, avisar func(string)) (erro error) {
	a, ativo, e := r.localizar(ctx)
	if e != nil || !ativo {
		return errors.New("destino indisponível")
	}
	f, e := os.OpenFile(caminho, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return errors.New("escolha um arquivo novo em pasta gravável")
	}
	defer func() {
		if f.Close() != nil {
			erro = errors.New("falha ao fechar o arquivo")
		}
		if erro != nil {
			os.Remove(caminho)
		}
	}()
	avisar("Exportando banco em formato Custom")
	soma := sha256.New()
	if a.executarFluxo(ctx, nil, io.MultiWriter(f, soma), "pg_dump", "-h", "/tmp", "-Fc", banco) != nil || f.Sync() != nil {
		return errors.New("falha na exportação com pg_dump")
	}
	avisar("Verificando arquivo com pg_restore")
	_, e = f.Seek(0, io.SeekStart)
	if e != nil {
		return errors.New("falha ao reler o arquivo")
	}
	if a.executarFluxo(ctx, f, io.Discard, "pg_restore", "--file=/dev/null") != nil {
		return errors.New("arquivo exportado ilegível pelo pg_restore")
	}
	avisar(fmt.Sprintf("SHA-256 · %x", soma.Sum(nil)))
	return ctx.Err()
}

func (c *Conferencia) conferirReferencias(ctx context.Context, d ambiente) error {
	const sql = `SELECT coalesce(json_agg(x),'[]') FROM (
 SELECT conname AS nome, n.nspname AS esquema,r.relname AS filha,m.nspname AS outro,p.relname AS pai,confmatchtype='f' AS completa,
 ARRAY(SELECT attname FROM unnest(conkey) WITH ORDINALITY k(num,i) JOIN pg_attribute ON attrelid=r.oid AND attnum=k.num ORDER BY i) AS locais,
 ARRAY(SELECT attname FROM unnest(confkey) WITH ORDINALITY k(num,i) JOIN pg_attribute ON attrelid=p.oid AND attnum=k.num ORDER BY i) AS referencias
 FROM pg_constraint JOIN pg_class r ON r.oid=conrelid JOIN pg_namespace n ON n.oid=r.relnamespace
 JOIN pg_class p ON p.oid=confrelid JOIN pg_namespace m ON m.oid=p.relnamespace
 WHERE contype='f' AND conparentid=0 AND n.nspname NOT LIKE 'pg!_%' ESCAPE '!' AND n.nspname<>'information_schema')x`
	buf := &limite{max: 8 << 20}
	var chaves []struct {
		Nome, Esquema, Filha, Outro, Pai string
		Completa                         bool
		Locais, Referencias              []string
	}
	if consultarValidacao(ctx, d, c.BancoDestino, sql, buf) != nil || buf.Len() >= buf.max || json.Unmarshal(buf.Bytes(), &chaves) != nil {
		return errors.New("falha ao listar chaves estrangeiras")
	}
	for _, fk := range chaves {
		if len(fk.Locais) == 0 || len(fk.Locais) != len(fk.Referencias) {
			return errors.New("chave estrangeira incompleta")
		}
		filha := pgx.Identifier{fk.Esquema, fk.Filha}.Sanitize()
		pai := pgx.Identifier{fk.Outro, fk.Pai}.Sanitize()
		var condicoes, presentes []string
		for i, v := range fk.Locais {
			campo := pgx.Identifier{"f", v}.Sanitize()
			presentes = append(presentes, campo+" IS NOT NULL")
			condicoes = append(condicoes, pgx.Identifier{"p", fk.Referencias[i]}.Sanitize()+"="+campo)
		}
		juntar := " AND "
		if fk.Completa {
			juntar = " OR "
		}
		q := "SELECT EXISTS (SELECT FROM " + filha + " f WHERE (" + strings.Join(presentes, juntar) + ") AND NOT EXISTS (SELECT FROM " + pai + " p WHERE " + strings.Join(condicoes, " AND ") + "))"
		var v bytes.Buffer
		if consultarValidacao(ctx, d, c.BancoDestino, q, &v) != nil {
			return errors.New("falha na verificação das referências")
		}
		if strings.TrimSpace(v.String()) != "f" {
			c.Divergencias = append(c.Divergencias, "Referência inconsistente · "+filha+" · "+fk.Nome)
		}
	}
	return nil
}
