package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCarregarConfiguracao(teste *testing.T) {
	diretorio := teste.TempDir()
	caminho := filepath.Join(diretorio, NomeArquivo)
	if _, erro := Carregar(caminho); !errors.Is(erro, os.ErrNotExist) {
		teste.Fatal(erro)
	}
	teste.Setenv("DATABASE_URL", "postgres://local")
	gravar := func(texto string) {
		teste.Helper()
		if erro := os.WriteFile(caminho, []byte(texto), 0600); erro != nil {
			teste.Fatal(erro)
		}
	}
	gravar(Modelo)
	configuracao, erro := Carregar(caminho)
	if erro != nil || configuracao.BancoDeDados.StringConexao != "postgres://local" || configuracao.Execucao.TempoLimite != 30*time.Second || !configuracao.Execucao.Transacao || configuracao.Migracoes.Diretorio != filepath.Join(diretorio, "migrations") {
		teste.Fatal(configuracao, erro)
	}
	for _, caso := range []struct{ original, substituto string }{
		{"postgres", "unknown"}, {"  table: migratex_schema_migrations", ""}, {"30s", "later"}, {"30s", "-1s"}, {"info", "verbose"}, {"text", "raw"}, {"true", "invalid"}, {"driver:", "typo:"}, {"database:", "database: ["}, {"DATABASE_URL", "MIGRATEX_TEST_MISSING_760822B5"},
	} {
		gravar(strings.Replace(Modelo, caso.original, caso.substituto, 1))
		if _, erro := Carregar(caminho); erro == nil {
			teste.Errorf("substituição indevida de %s por %q aceita", caso.original, caso.substituto)
		}
	}
}
