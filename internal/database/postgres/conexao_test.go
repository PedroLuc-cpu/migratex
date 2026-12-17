package postgres

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIdentificador(teste *testing.T) {
	for _, nome := range []string{"", "1abc", "public.tabela", "a; DROP TABLE b", "a\"b", strings.Repeat("a", 64)} {
		if validarTabela(nome) == nil {
			teste.Errorf("identificador aceito: %q", nome)
		}
	}
	if erro := validarTabela("migratex_schema_migrations"); erro != nil {
		teste.Fatal(erro)
	}
}

func TestErroSemCredenciais(teste *testing.T) {
	for _, causa := range []error{errors.New("postgres://usuario:segredo@localhost"), &pgconn.PgError{Code: "28P01", Message: "segredo"}} {
		if strings.Contains(falha(teste.Context(), "conectar", causa).Error(), "segredo") {
			teste.Fatal("credencial exposta")
		}
	}
}
