package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSeguranca(teste *testing.T) {
	caminho := filepath.Join(teste.TempDir(), NomeArquivo)
	carregar := func(texto string) (Configuracao, error) {
		if erro := os.WriteFile(caminho, []byte(texto), 0600); erro != nil {
			teste.Fatal(erro)
		}
		return CarregarLocal(caminho)
	}
	antiga := Modelo[:strings.Index(Modelo, "safety:")] + Modelo[strings.Index(Modelo, "logging:"):]
	if configuracao, erro := carregar(antiga); erro != nil || !configuracao.Seguranca.ExigirConfirmacao {
		teste.Fatal(erro)
	}
	for _, opcao := range []string{"allow_dirty", "allow_checksum_mismatch"} {
		if _, erro := carregar(strings.Replace(Modelo, opcao+": false", opcao+": true", 1)); erro == nil {
			teste.Fatal(opcao)
		}
	}
	if _, erro := carregar(strings.Replace(Modelo, "require_confirmation: true", "require_confirmation: talvez", 1)); erro == nil {
		teste.Fatal("booleano inválido")
	}
}
