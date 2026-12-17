package postgres

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
)

const esquemas = " n.nspname NOT LIKE 'pg\\_%' AND n.nspname <> 'information_schema' "
const classes = " FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE " + esquemas

func principal(numero int) int {
	if numero < 100000 {
		return numero / 100
	}
	return numero / 10000
}

func (a Adaptador) Inspecionar(ctx context.Context, alias string) (u.Banco, error) {
	acesso, erro := a.acesso(alias)
	if erro != nil {
		return u.Banco{}, erro
	}
	conexao, erro := acesso.conectar(ctx)
	if erro != nil {
		return u.Banco{}, erro
	}
	defer fechar(conexao)
	tx, erro := conexao.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if erro != nil {
		return u.Banco{}, fmt.Errorf("iniciar inspeção somente leitura")
	}
	defer tx.Rollback(ctx)
	b := u.Banco{Alias: alias, Objetos: map[string]string{}, Dados: map[string]string{}, Permissoes: map[string]string{}, Parametros: map[string]string{}}
	erro = tx.QueryRow(ctx, `SELECT current_setting('server_version_num')::int,current_setting('server_version'),version(), pg_encoding_to_char(encoding),datcollate||'/'||datctype,pg_database_size(oid),NOT pg_is_in_recovery(),current_setting('is_superuser')='on' FROM pg_database WHERE datname=current_database()`).Scan(&b.Numero, &b.Versao, &b.Plataforma, &b.Codificacao, &b.Locale, &b.Bytes, &b.Primario, &b.Administrador)
	if erro != nil {
		return u.Banco{}, fmt.Errorf("não foi possível identificar a versão e o ambiente de %s", alias)
	}
	b.Identidade = hash(acesso.host, acesso.porta, acesso.banco, acesso.usuario, acesso.ssl)
	if b.Numero >= 100000 {
		if tx.QueryRow(ctx, "SELECT system_identifier::text FROM pg_control_system()").Scan(&b.Cluster) != nil {
			return u.Banco{}, fmt.Errorf("sem acesso a pg_control_system em %s", alias)
		}
	} else {
		b.Cluster = "legado-" + hash(acesso.host, acesso.porta)
	}
	for _, item := range []struct {
		destino *[]string
		sql     string
	}{
		{&b.Bancos, "SELECT datname FROM pg_database WHERE NOT datistemplate"},
		{&b.Papeis, "SELECT rolname FROM pg_roles WHERE rolname NOT LIKE 'pg\\_%'"},
		{&b.Espacos, "SELECT spcname FROM pg_tablespace WHERE spcname NOT IN ('pg_default','pg_global')"},
		{&b.Esquemas, "SELECT n.nspname FROM pg_namespace n WHERE " + esquemas},
		{&b.Bibliotecas, "SELECT DISTINCT p.probin FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE " + esquemas + " AND p.probin IS NOT NULL AND p.probin<>''"},
	} {
		lista, erro := listar(ctx, tx, item.sql)
		if erro != nil {
			return u.Banco{}, erro
		}
		*item.destino = lista
	}
	for _, item := range []struct {
		destino *map[string]string
		sql     string
	}{
		{&b.Extensoes, "SELECT extname,extversion FROM pg_extension"},
		{&b.Disponiveis, "SELECT name,version FROM pg_available_extension_versions ORDER BY name,version"},
		{&b.Parametros, "SELECT name,setting FROM pg_settings WHERE name IN ('block_size','data_checksums','wal_level','shared_preload_libraries','server_encoding','max_prepared_transactions','integer_datetimes','lc_monetary')"},
	} {
		valores, erro := pares(ctx, tx, item.sql)
		if erro != nil {
			return u.Banco{}, erro
		}
		*item.destino = valores
	}
	if erro := inventariar(ctx, tx, &b); erro != nil {
		return u.Banco{}, erro
	}
	for nome, consulta := range a.Verificacoes {
		var ok bool
		if tx.QueryRow(ctx, consulta, pgx.QueryExecModeExec).Scan(&ok) != nil || !ok {
			return u.Banco{}, fmt.Errorf("verificação %s falhou em %s", nome, alias)
		}
		b.Parametros["check:"+nome] = hash(consulta)
	}
	return b, nil
}

func hash(valores ...string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(valores, "\x00"))))
}
func listar(ctx context.Context, tx pgx.Tx, sql string) ([]string, error) {
	linhas, erro := tx.Query(ctx, sql)
	if erro != nil {
		return nil, fmt.Errorf("consultar catálogo PostgreSQL")
	}
	lista, erro := pgx.CollectRows(linhas, pgx.RowTo[string])
	if erro != nil {
		return nil, fmt.Errorf("ler catálogo PostgreSQL")
	}
	sort.Strings(lista)
	return lista, nil
}
func pares(ctx context.Context, tx pgx.Tx, sql string) (map[string]string, error) {
	linhas, erro := tx.Query(ctx, sql)
	if erro != nil {
		return nil, fmt.Errorf("consultar parâmetros do PostgreSQL")
	}
	defer linhas.Close()
	valores := map[string]string{}
	var chave, valor string
	for linhas.Next() {
		if linhas.Scan(&chave, &valor) != nil {
			return nil, fmt.Errorf("ler parâmetros")
		}
		if anterior, ok := valores[chave]; ok {
			valor = anterior + "," + valor
		}
		valores[chave] = valor
	}
	if linhas.Err() != nil {
		return nil, fmt.Errorf("leitura incompleta de parâmetros")
	}
	return valores, nil
}

func inventariar(ctx context.Context, tx pgx.Tx, b *u.Banco) error {
	const objeto = "quote_ident(n.nspname)||'.'||quote_ident(c.relname)"
	consultas := map[string]string{
		"tabelas":    "SELECT " + objeto + classes + " AND c.relkind IN ('r','p')",
		"relações":   "SELECT c.relkind::text||':'||" + objeto + classes + " AND c.relkind IN ('r','p','v','m','S','f','i','I')",
		"colunas":    "SELECT " + objeto + "||':'||a.attnum||':'||a.attname||':'||format_type(a.atttypid,a.atttypmod)||':'||a.attnotnull FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE " + esquemas + " AND a.attnum>0 AND NOT a.attisdropped AND c.relkind IN ('r','p','v','m','f')",
		"rotinas":    "SELECT n.nspname||'.'||p.proname||'('||oidvectortypes(p.proargtypes)||')' FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE " + esquemas,
		"tipos":      "SELECT n.nspname||'.'||t.typname FROM pg_type t JOIN pg_namespace n ON n.oid=t.typnamespace WHERE " + esquemas + " AND t.typtype IN ('e','d','r')",
		"gatilhos":   "SELECT " + objeto + "||':'||t.tgname||':'||t.tgenabled::text FROM pg_trigger t JOIN pg_class c ON c.oid=t.tgrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE " + esquemas + " AND NOT t.tgisinternal",
		"restrições": "SELECT n.nspname||':'||c.conname||':'||c.contype::text FROM pg_constraint c JOIN pg_namespace n ON n.oid=c.connamespace WHERE " + esquemas + " AND c.contype<>'n'",
		"inválidos":  "SELECT n.nspname||':'||c.conname FROM pg_constraint c JOIN pg_namespace n ON n.oid=c.connamespace WHERE " + esquemas + " AND NOT c.convalidated UNION ALL SELECT c.relname FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid WHERE NOT i.indisvalid",
		"collations": "SELECT n.nspname||'.'||c.collname FROM pg_collation c JOIN pg_namespace n ON n.oid=c.collnamespace WHERE " + esquemas,
		"permissões": "SELECT " + objeto + "||':'||pg_get_userbyid(c.relowner)||':'||coalesce(c.relacl::text,'')" + classes + " AND c.relkind IN ('r','p','v','m','S','f')",
	}
	b.Vazio = len(b.Extensoes) == 1 && b.Extensoes["plpgsql"] != "" && len(b.Esquemas) == 1 && b.Esquemas[0] == "public"
	for nome, sql := range consultas {
		lista, erro := listar(ctx, tx, sql)
		if erro != nil {
			return fmt.Errorf("inspecionar %s: %w", nome, erro)
		}
		valor := fmt.Sprintf("%d:%s", len(lista), hash(lista...))
		if nome == "permissões" {
			b.Permissoes[nome] = valor
		} else {
			b.Objetos[nome] = valor
		}
		if len(lista) > 0 {
			b.Vazio = false
		}
	}
	tabelas, erro := listar(ctx, tx, "SELECT "+objeto+classes+" AND c.relkind IN ('r','m') AND c.relispopulated")
	if erro != nil {
		return erro
	}
	for _, nome := range tabelas {
		if erro := resumir(ctx, tx, b, nome, "SELECT row_to_json(t)::text FROM ONLY "+nome+" t"); erro != nil {
			return erro
		}
	}
	sequencias, erro := listar(ctx, tx, "SELECT "+objeto+classes+" AND c.relkind='S'")
	if erro != nil {
		return erro
	}
	for _, nome := range sequencias {
		if erro := resumir(ctx, tx, b, nome, "SELECT last_value::text||':'||is_called::text FROM "+nome); erro != nil {
			return erro
		}
	}
	if erro := resumir(ctx, tx, b, "large_objects", "SELECT loid::text||':'||pageno::text||':'||encode(data,'hex') FROM pg_largeobject"); erro != nil {
		return erro
	}
	if erro := resumir(ctx, tx, b, "large_object_owners", "SELECT oid::text||':'||pg_get_userbyid(lomowner)||':'||coalesce(lomacl::text,'') FROM pg_largeobject_metadata"); erro != nil {
		return erro
	}
	if !strings.HasPrefix(b.Dados["large_object_owners"], "0:") {
		b.Vazio = false
	}
	if !strings.HasPrefix(b.Dados["large_objects"], "0:") {
		b.Vazio = false
	}
	return nil
}

// Ordenação no servidor, com leitura incremental e sem persistir linhas de dados.
func resumir(ctx context.Context, tx pgx.Tx, b *u.Banco, nome, sql string) error {
	linhas, erro := tx.Query(ctx, "SELECT valor FROM ("+sql+") AS itens(valor) ORDER BY valor COLLATE \"C\"")
	if erro != nil {
		return fmt.Errorf("ler dados de %s", nome)
	}
	defer linhas.Close()
	soma := sha256.New()
	var total int64
	for linhas.Next() {
		linha := linhas.RawValues()[0]
		fmt.Fprintf(soma, "%d:", len(linha))
		soma.Write(linha)
		total++
	}
	if linhas.Err() != nil {
		return fmt.Errorf("leitura incompleta de %s", nome)
	}
	b.Dados[nome] = fmt.Sprintf("%d:%x", total, soma.Sum(nil))
	return nil
}
