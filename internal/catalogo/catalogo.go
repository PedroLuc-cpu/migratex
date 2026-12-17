// Package catalogo inspeciona objetos PostgreSQL e planeja mudanças restritas.
package catalogo

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"strconv"
	"strings"
)

type Objeto struct {
	Esquema, Tipo, Nome, Definicao, Comentario string
	Linhas, Bytes                              int64
	Colunas, Indices, Restricoes, Dependencias []string
	Referencias                                []string
}

func (o Objeto) chave() string { return o.Tipo + " " + o.Nome }
func Ler(ctx context.Context, c *pgx.Conn, esquema string) ([]Objeto, error) {
	tx, erro := c.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if erro != nil {
		return nil, erro
	}
	defer tx.Rollback(ctx)
	if _, erro = tx.Exec(ctx, "SET LOCAL search_path=pg_catalog"); erro != nil {
		return nil, erro
	}
	linhas, erro := tx.Query(ctx, `SELECT n.nspname,case c.relkind when 'r' then 'Tabela' when 'p' then 'Particionada' when 'v' then 'View' when 'm' then 'View materializada' else 'Sequência' end,c.relname,
case when c.relkind in ('v','m') then pg_get_viewdef(c.oid,true) else '' end,coalesce(obj_description(c.oid,'pg_class'),''),c.reltuples::bigint,pg_total_relation_size(c.oid),
array(select quote_ident(a.attname)||' '||format_type(a.atttypid,a.atttypmod)||case when a.attnotnull then ' NOT NULL' else '' end||coalesce(' DEFAULT '||pg_get_expr(d.adbin,d.adrelid),'') from pg_attribute a left join pg_attrdef d on d.adrelid=a.attrelid and d.adnum=a.attnum where a.attrelid=c.oid and a.attnum>0 and not a.attisdropped order by a.attnum),
array(select pg_get_indexdef(indexrelid) from pg_index where indrelid=c.oid order by 1),
array(select 'CONSTRAINT '||quote_ident(conname)||' '||pg_get_constraintdef(oid) from pg_constraint where conrelid=c.oid and contype<>'n' order by 1),
array(select distinct pg_describe_object(classid,objid,objsubid) from pg_depend where refclassid='pg_class'::regclass and refobjid=c.oid order by 1),
array(select distinct t.relname::text from pg_constraint f join pg_class t on t.oid=f.confrelid where f.conrelid=c.oid and f.contype='f' and t.relnamespace=c.relnamespace order by 1)
from pg_class c join pg_namespace n on n.oid=c.relnamespace where c.relkind in ('r','p','v','m','S') and n.nspname !~ '^pg_' and n.nspname<>'information_schema' and ($1='' or n.nspname=$1) order by 1,2,3 limit 5001`, esquema)
	if erro != nil {
		return nil, erro
	}
	lista := []Objeto{}
	for linhas.Next() {
		var o Objeto
		if erro = linhas.Scan(&o.Esquema, &o.Tipo, &o.Nome, &o.Definicao, &o.Comentario, &o.Linhas, &o.Bytes, &o.Colunas, &o.Indices, &o.Restricoes, &o.Dependencias, &o.Referencias); erro != nil {
			return nil, erro
		}
		lista = append(lista, o)
	}
	if erro = linhas.Err(); erro != nil {
		return nil, erro
	}
	if len(lista) > 5000 {
		return nil, errors.New("selecione um schema menor")
	}
	rotina := "'Função'"
	filtro := "not p.proisagg"
	maior, erro := strconv.Atoi(strings.Split(c.PgConn().ParameterStatus("server_version"), ".")[0])
	if erro != nil {
		return nil, erro
	}
	if maior >= 11 {
		rotina = "case when p.prokind='p' then 'Procedimento' else 'Função' end"
		filtro = "p.prokind in ('f','p')"
	}
	linhas, erro = tx.Query(ctx, fmt.Sprintf(`select n.nspname,%s,p.proname||'('||oidvectortypes(p.proargtypes)||')',pg_get_functiondef(p.oid) from pg_proc p join pg_namespace n on n.oid=p.pronamespace where %s and n.nspname !~ '^pg_' and n.nspname<>'information_schema' and ($1='' or n.nspname=$1)
union all select n.nspname,'Extensão',e.extname,e.extversion from pg_extension e join pg_namespace n on n.oid=e.extnamespace where ($1='' or n.nspname=$1)
union all select n.nspname,'Tipo',t.typname,t.typtype::text from pg_type t join pg_namespace n on n.oid=t.typnamespace where t.typtype in ('e','d','r') and n.nspname !~ '^pg_' and n.nspname<>'information_schema' and ($1='' or n.nspname=$1) order by 1,2,3`, rotina, filtro), esquema)
	if erro != nil {
		return nil, erro
	}
	for linhas.Next() {
		var o Objeto
		if erro = linhas.Scan(&o.Esquema, &o.Tipo, &o.Nome, &o.Definicao); erro != nil {
			return nil, erro
		}
		lista = append(lista, o)
	}
	return lista, linhas.Err()
}
