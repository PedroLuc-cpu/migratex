package migration

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const versaoTeste = "20261217090000"

func gravarOriginal(teste *testing.T, caminho string) {
	teste.Helper()
	if erro := os.WriteFile(caminho, []byte("original"), 0600); erro != nil {
		teste.Fatal(erro)
	}
}

func verificarConteudo(teste *testing.T, caminho, esperado string) {
	teste.Helper()
	conteudo, erro := os.ReadFile(caminho)
	if erro != nil || string(conteudo) != esperado {
		teste.Fatalf("%s: valor recebido %q, %v", caminho, conteudo, erro)
	}
}

func TestCriarMigracao(teste *testing.T) {
	diretorio := teste.TempDir()
	instante := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	for _, nome := range []string{"", "  ", "../abc", "123", "bad!", "a__b"} {
		if _, erro := Criar(diretorio, nome, instante); erro == nil {
			teste.Errorf("nome aceito indevidamente: %q", nome)
		}
	}
	if _, erro := Criar(filepath.Join(diretorio, "missing"), "users", instante); !errors.Is(erro, ErroDiretorioInexistente) {
		teste.Fatal(erro)
	}
	migracao, erro := Criar(diretorio, " Create Users-Table ", instante)
	if erro != nil {
		teste.Fatal(erro)
	}
	base := filepath.Join(diretorio, versaoTeste+"_create_users_table")
	if migracao.ArquivoUp != base+".up.sql" || migracao.ArquivoDown != base+".down.sql" {
		teste.Fatal(migracao)
	}
	cabecalho := "-- Migration: create_users_table\n-- Version: " + versaoTeste + "\n-- Direction: "
	verificarConteudo(teste, migracao.ArquivoUp, cabecalho+"UP\n\n")
	verificarConteudo(teste, migracao.ArquivoDown, cabecalho+"DOWN\n\n")
	gravarOriginal(teste, migracao.ArquivoUp)
	for _, nome := range []string{migracao.Nome, "another"} {
		if _, erro := Criar(diretorio, nome, instante); !errors.Is(erro, ErroVersaoDuplicada) {
			teste.Fatal(erro)
		}
	}
	verificarConteudo(teste, migracao.ArquivoUp, "original")
	anterior, erro := Criar(diretorio, "earlier", instante.Add(-time.Second))
	if erro != nil {
		teste.Fatal(erro)
	}
	todas, erro := Descobrir(diretorio)
	if erro != nil || !slices.Equal(todas, []Migracao{anterior, migracao}) {
		teste.Fatal(todas, erro)
	}
}

func TestFalhaParcial(teste *testing.T) {
	diretorio := teste.TempDir()
	migracao := Migracao{versaoTeste, "users", filepath.Join(diretorio, "up"), filepath.Join(diretorio, "down")}
	gravarOriginal(teste, migracao.ArquivoDown)
	if erro := migracao.gravarPar(); !errors.Is(erro, os.ErrExist) {
		teste.Fatal(erro)
	}
	if _, erro := os.Stat(migracao.ArquivoUp); !errors.Is(erro, os.ErrNotExist) {
		teste.Fatalf("o arquivo UP não foi removido: %v", erro)
	}
	verificarConteudo(teste, migracao.ArquivoDown, "original")
}

func TestDescoberta(teste *testing.T) {
	const arquivoUp = versaoTeste + "_users.up.sql"
	const arquivoDown = versaoTeste + "_users.down.sql"
	for _, caso := range []struct {
		nome     string
		arquivos []string
		esperado error
	}{
		{"empty", nil, nil}, {"placeholder", []string{".gitkeep"}, nil}, {"up", []string{arquivoUp}, ErroDownAusente}, {"down", []string{arquivoDown}, ErroUpAusente},
		{"duplicate", []string{arquivoUp, arquivoDown, versaoTeste + "_other.up.sql"}, ErroVersaoDuplicada},
		{"invalid", []string{versaoTeste + "_Bad.up.sql"}, ErroArquivoInvalido}, {"date", []string{"20260230090000_users.up.sql"}, ErroArquivoInvalido}, {"other", []string{"readme.txt"}, ErroArquivoInvalido},
	} {
		teste.Run(caso.nome, func(teste *testing.T) {
			diretorio := teste.TempDir()
			for _, arquivo := range caso.arquivos {
				gravarOriginal(teste, filepath.Join(diretorio, arquivo))
			}
			obtido, erro := Descobrir(diretorio)
			if !errors.Is(erro, caso.esperado) || len(obtido) != 0 {
				teste.Fatal(obtido, erro)
			}
		})
	}
}
