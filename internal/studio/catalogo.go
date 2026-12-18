package studio

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/pedroluc-cpu/migratex/internal/catalogo"
)

func inventariar(ctx context.Context, tx pgx.Tx) (Inventario, error) {
	var inv Inventario
	if e := tx.QueryRow(ctx, "SHOW server_version").Scan(&inv.Servidor); e != nil {
		return inv, e
	}
	linhas, e := tx.Query(ctx, strings.TrimPrefix(catalogo.ConsultaInventario(), "SET search_path=pg_catalog;"))
	if e != nil {
		return inv, e
	}
	defer linhas.Close()
	inv.Objetos = []Objeto{}
	for linhas.Next() {
		var o Objeto
		if e := linhas.Scan(&o); e != nil {
			return inv, e
		}
		if len(inv.Objetos) == 5000 {
			inv.Parcial = true
			break
		}
		inv.Objetos = append(inv.Objetos, o)
	}
	return inv, linhas.Err()
}

const indice = `WITH espacos AS (
 SELECT oid,nspname FROM pg_namespace WHERE nspname !~ '^pg_' AND nspname <> 'information_schema'
), objetos(classe,id,esquema,tipo,nome) AS (
 SELECT 'pg_namespace',oid,nspname,'Schema',nspname FROM espacos
 UNION ALL SELECT 'pg_class',c.oid,n.nspname,CASE c.relkind WHEN 'r' THEN 'Tabela' WHEN 'p' THEN 'Particionada' WHEN 'v' THEN 'View' WHEN 'm' THEN 'Materializada' WHEN 'S' THEN 'Sequence' ELSE 'Índice' END,c.relname
 FROM pg_class c JOIN espacos n ON c.relnamespace=n.oid WHERE relkind IN ('r','p','v','m','S','i','I')
 UNION ALL SELECT 'pg_proc',p.oid,n.nspname,CASE prokind WHEN 'p' THEN 'Procedure' ELSE 'Função' END,proname||'('||pg_get_function_identity_arguments(p.oid)||')' FROM pg_proc p JOIN espacos n ON pronamespace=n.oid WHERE prokind IN ('f','p','w')
 UNION ALL SELECT 'pg_trigger',t.oid,n.nspname,'Trigger',c.relname||'.'||tgname FROM pg_trigger t JOIN pg_class c ON tgrelid=c.oid JOIN espacos n ON relnamespace=n.oid WHERE NOT tgisinternal
 UNION ALL SELECT 'pg_type',t.oid,n.nspname,'Tipo',typname FROM pg_type t JOIN espacos n ON typnamespace=n.oid LEFT JOIN pg_class c ON c.oid=typrelid WHERE typtype IN ('d','e','r','m') OR c.relkind='c'
 UNION ALL SELECT 'pg_constraint',t.oid,n.nspname,'Restrição',coalesce(c.relname||'.','')||conname FROM pg_constraint t JOIN espacos n ON connamespace=n.oid LEFT JOIN pg_class c ON c.oid=conrelid
) `

func resumo(ctx context.Context, tx pgx.Tx) (map[string]any, error) {
	var v map[string]any
	e := tx.QueryRow(ctx, indice+`SELECT json_build_object('Banco',datname,'PostgreSQL',current_setting('server_version'),'Encoding',pg_encoding_to_char(encoding),'Collation',datcollate,'Locale',datctype,'Tamanho',pg_size_pretty(pg_database_size(oid)),
 'Registros estimados',(select case when min(reltuples)>=0 then sum(reltuples::bigint) end from pg_class join espacos on relnamespace=espacos.oid where relkind='r'),
 'Grupos',(SELECT json_agg(g) FROM (SELECT esquema,tipo,count(*) total FROM objetos GROUP BY esquema,tipo ORDER BY 1,2) g))
 FROM pg_database WHERE datname=current_database()`).Scan(&v)
	return v, e
}

type Item struct{ Classe, ID, Esquema, Tipo, Nome string }

func objetos(ctx context.Context, tx pgx.Tx, p Pedido) ([]Item, error) {
	if p.Inicio < 0 || p.Inicio > 1000000 || len(p.Busca) > 500 {
		return nil, errors.New("busca inválida")
	}
	linhas, e := tx.Query(ctx, indice+`SELECT classe,id::text,esquema,tipo,nome FROM objetos WHERE ($1='' OR esquema=$1) AND ($2='' OR tipo=$2) AND strpos(lower(nome),lower($3))>0 ORDER BY esquema,tipo,nome,id LIMIT 101 OFFSET $4`, p.Esquema, p.Tipo, p.Busca, p.Inicio)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(linhas, pgx.RowToStructByPos[Item])
}

type Detalhes struct {
	Item
	DDL                                         string
	Colunas                                     []Coluna
	Restricoes, Indices, Relacoes, Dependencias []map[string]any
}

func lista(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]map[string]any, error) {
	linhas, e := tx.Query(ctx, "SELECT row_to_json(x) FROM ("+sql+") x LIMIT 2001", args...)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(linhas, pgx.RowTo[map[string]any])
}
func inspecionar(ctx context.Context, tx pgx.Tx, p Pedido) (any, error) {
	var d Detalhes
	e := tx.QueryRow(ctx, indice+"SELECT classe,id::text,esquema,tipo,nome FROM objetos WHERE classe=$1 AND id=$2::text::oid", p.Classe, p.Objeto).Scan(&d.Classe, &d.ID, &d.Esquema, &d.Tipo, &d.Nome)
	if e != nil {
		return nil, e
	}
	if d.Classe == "pg_class" && d.Tipo != "Sequence" && d.Tipo != "Índice" {
		if d.Colunas, e = colunas(ctx, tx, d.ID); e != nil {
			return nil, e
		}
		if p.Acao != "detalhes" {
			if d.Tipo != "Tabela" {
				return nil, errors.New("leitura limitada a tabelas físicas")
			}
			return dados(ctx, tx, d, p)
		}
		if d.Restricoes, e = lista(ctx, tx, restricoes, d.ID); e != nil {
			return nil, e
		}
		if d.Indices, e = lista(ctx, tx, indices, d.ID); e != nil {
			return nil, e
		}
		if d.Relacoes, e = lista(ctx, tx, relacoes, d.ID); e != nil {
			return nil, e
		}
	}
	if p.Acao != "detalhes" {
		return nil, errors.New("objeto sem dados")
	}
	if d.Dependencias, e = lista(ctx, tx, dependencias, d.Classe, d.ID); e != nil {
		return nil, e
	}
	e = definicao(ctx, tx, &d)
	return d, e
}

const restricoes = `SELECT conname "Nome",CASE contype WHEN 'p' THEN 'PK' WHEN 'f' THEN 'FK' WHEN 'u' THEN 'Unique' WHEN 'c' THEN 'Check' WHEN 'x' THEN 'Exclusão' WHEN 'n' THEN 'NOT NULL' ELSE contype::text END "Tipo",pg_get_constraintdef(oid,true) "Definição",convalidated "Validada",nullif(confrelid,0)::regclass::text "Referência" FROM pg_constraint WHERE conrelid=$1::text::oid ORDER BY conname`
const indices = `SELECT c.relname "Nome",a.amname "Método",pg_get_indexdef(indexrelid) "Definição",indisunique "Único",indisprimary "PK",indpred IS NOT NULL "Parcial",pg_size_pretty(pg_relation_size(c.oid)) "Tamanho" FROM pg_index i JOIN pg_class c ON c.oid=indexrelid JOIN pg_am a ON a.oid=c.relam WHERE indrelid=$1::text::oid`
const relacoes = `SELECT conname "Nome",conrelid::regclass::text "Origem",confrelid::regclass::text "Destino",pg_get_constraintdef(oid) "Definição",convalidated "Validada",
 CASE WHEN EXISTS(SELECT FROM pg_constraint u WHERE u.conrelid=f.conrelid AND u.contype IN ('p','u') AND u.conkey=f.conkey) THEN '1:1' ELSE 'N:1' END "Cardinalidade estimada",
 EXISTS(SELECT FROM pg_constraint b WHERE b.conrelid=f.confrelid AND b.confrelid=f.conrelid AND b.contype='f') "Ciclo direto",
 (CASE WHEN conrelid=$1::text::oid THEN confrelid ELSE conrelid END)::text "Abrir"
 FROM pg_constraint f WHERE contype='f' AND $1::text::oid IN (conrelid,confrelid)`
const dependencias = `WITH alvo AS (SELECT $1::text::regclass classe,$2::text::oid id),
 vinculos AS (
 SELECT a.*,d.classid,d.objid,d.refclassid,d.refobjid FROM alvo a JOIN pg_depend d ON
 (d.classid=a.classe AND d.objid=a.id) OR (d.refclassid=a.classe AND d.refobjid=a.id)
 OR (a.classe='pg_class'::regclass AND (
 (d.classid='pg_rewrite'::regclass AND d.objid IN (SELECT oid FROM pg_rewrite WHERE ev_class=a.id))
 OR (d.classid='pg_attrdef'::regclass AND d.objid IN (SELECT oid FROM pg_attrdef WHERE adrelid=a.id))
 OR (d.classid='pg_trigger'::regclass AND d.objid IN (SELECT oid FROM pg_trigger WHERE tgrelid=a.id AND NOT tgisinternal))))
 )
 SELECT DISTINCT CASE WHEN refclassid=classe AND refobjid=id THEN 'Dependente' ELSE 'Depende de' END "Sentido",
 CASE WHEN refclassid=classe AND refobjid=id THEN CASE WHEN classid='pg_rewrite'::regclass THEN (SELECT pg_describe_object('pg_class'::regclass,ev_class,0) FROM pg_rewrite WHERE oid=objid) ELSE pg_describe_object(classid,objid,0) END ELSE pg_describe_object(refclassid,refobjid,0) END "Objeto",
 CASE WHEN refclassid=classe AND refobjid=id THEN
 CASE WHEN classid='pg_rewrite'::regclass THEN (SELECT ev_class::text FROM pg_rewrite WHERE oid=objid)
 WHEN classid='pg_class'::regclass THEN objid::text END
 WHEN refclassid='pg_class'::regclass THEN refobjid::text END "Abrir" FROM vinculos ORDER BY 1,2`
