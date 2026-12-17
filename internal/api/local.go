package api

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
)

func (s *Servidor) Backup(caminho string) error {
	if !s.reservar() {
		return fmt.Errorf("aguarde a conclusão da operação")
	}
	defer s.liberar()
	_, erro := s.db.Exec("VACUUM INTO ?", caminho)
	return erro
}

// Pagina limita a consulta a uma relação ordinária do catálogo de aplicação.
func (s *Servidor) Pagina(ctx context.Context, id, esquema, tabela string, pagina int) Resposta {
	if pagina < 0 || pagina > 1000000 {
		return recusar(400, "Página inválida")
	}
	c, senha, erro := s.buscar(id)
	if erro != nil {
		return recusar(404, "Conexão não encontrada")
	}
	db, erro := pgx.Connect(ctx, c.url(senha))
	if erro != nil {
		return recusar(502, "Banco indisponível")
	}
	defer db.Close(ctx)
	tx, erro := db.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if erro != nil {
		return recusar(500, "Falha ao iniciar leitura")
	}
	defer tx.Rollback(ctx)
	if _, erro = tx.Exec(ctx, "SET LOCAL search_path=pg_catalog"); erro != nil {
		return recusar(500, "Falha ao limitar consulta")
	}
	var permitida bool
	erro = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=$1 AND c.relname=$2 AND c.relkind='r' AND n.nspname !~ '^pg_' AND n.nspname<>'information_schema')`, esquema, tabela).Scan(&permitida)
	if erro != nil || !permitida {
		return recusar(404, "Tabela não encontrada")
	}
	nome := pgx.Identifier{esquema, tabela}.Sanitize()
	linhas, erro := tx.Query(ctx, "SELECT * FROM ONLY "+nome+" ORDER BY ctid LIMIT 51 OFFSET $1", pgx.QueryResultFormats{pgx.TextFormatCode}, pagina*50)
	if erro != nil {
		return recusar(422, "Falha ao consultar tabela")
	}
	defer linhas.Close()
	colunas := []string{}
	for _, campo := range linhas.FieldDescriptions() {
		colunas = append(colunas, campo.Name)
	}
	dados := [][]any{}
	for linhas.Next() {
		valores := []any{}
		for _, v := range linhas.RawValues() {
			if v == nil {
				valores = append(valores, nil)
			} else if len(v) > 1024 {
				valores = append(valores, string(v[:1024])+"…")
			} else {
				valores = append(valores, string(v))
			}
		}
		dados = append(dados, valores)
	}
	if linhas.Err() != nil {
		return recusar(422, "Consulta interrompida")
	}
	return sucesso(map[string]any{"Colunas": colunas, "Linhas": dados[:min(50, len(dados))], "Mais": len(dados) > 50})
}
