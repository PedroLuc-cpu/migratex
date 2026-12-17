package catalogo

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"io"
	"slices"
)

func Transferir(ctx context.Context, origem, destino *pgx.Conn, esqA, esqB string, tabelas []string, diferencas []Diferenca, avisar func(string)) error {
	if len(tabelas) == 0 {
		return errors.New("selecione tabelas")
	}
	a, erro := origem.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if erro != nil {
		return errors.New("falha ao abrir snapshot")
	}
	defer a.Rollback(ctx)
	b, erro := destino.Begin(ctx)
	if erro != nil {
		return errors.New("falha ao abrir transação de destino")
	}
	defer b.Rollback(ctx)
	for _, tx := range []pgx.Tx{a, b} {
		if _, erro = tx.Exec(ctx, "SET LOCAL search_path=pg_catalog; SET LOCAL DateStyle='ISO, YMD'; SET LOCAL IntervalStyle='postgres'; SET LOCAL TimeZone='UTC'; SET LOCAL lock_timeout='5s'"); erro != nil {
			return errors.New("falha ao configurar sessão")
		}
	}
	for _, nome := range tabelas {
		if !slices.ContainsFunc(diferencas, func(d Diferenca) bool {
			return d.Estado == "Igual" && d.Origem != nil && d.Origem.Tipo == "Tabela" && d.Origem.Nome == nome
		}) {
			return errors.New("estrutura incompatível ou tabela ausente")
		}
		de := pgx.Identifier{esqA, nome}.Sanitize()
		para := pgx.Identifier{esqB, nome}.Sanitize()
		if _, erro = b.Exec(ctx, "LOCK TABLE ONLY "+para+" IN ACCESS EXCLUSIVE MODE NOWAIT"); erro != nil {
			return errors.New("destino ocupado")
		}
		var vazio bool
		if b.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM ONLY "+para+") AND NOT EXISTS(SELECT FROM pg_inherits WHERE inhrelid=$1::regclass OR inhparent=$1::regclass)", para).Scan(&vazio) != nil || !vazio {
			return errors.New("exige destino vazio e sem herança")
		}
		avisar("Copiando " + nome)
		leitor, escritor := io.Pipe()
		fim := make(chan error, 1)
		go func() {
			_, falha := a.Conn().PgConn().CopyTo(ctx, escritor, "COPY (SELECT * FROM ONLY "+de+") TO STDOUT")
			escritor.CloseWithError(falha)
			fim <- falha
		}()
		tag, erro := b.Conn().PgConn().CopyFrom(ctx, leitor, "COPY "+para+" FROM STDIN")
		leitor.CloseWithError(erro)
		if falha := <-fim; falha != nil || erro != nil {
			return errors.New("falha no COPY. Verifique tipos, permissões e dependências")
		}
		var total int64
		if b.QueryRow(ctx, "SELECT count(*) FROM ONLY "+para).Scan(&total) != nil || total != tag.RowsAffected() {
			return errors.New("divergência de contagem")
		}
		avisar(fmt.Sprintf("%s · %d linhas na transação", nome, total))
	}
	if b.Commit(ctx) != nil {
		return errors.New("commit sem confirmação. Verifique o destino")
	}
	return nil
}
