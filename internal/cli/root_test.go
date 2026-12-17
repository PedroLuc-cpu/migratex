package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pedroluc-cpu/migratex/internal/migration"
)

func TestComandos(teste *testing.T) {
	diretorio := filepath.Join(teste.TempDir(), "database")
	executar := func(argumentos ...string) string {
		teste.Helper()
		raiz := NovoComandoRaiz()
		var saida bytes.Buffer
		raiz.SetOut(&saida)
		raiz.SetArgs(argumentos)
		if erro := raiz.Execute(); erro != nil {
			teste.Fatal(erro)
		}
		return saida.String()
	}
	teste.Setenv("DATABASE_URL", "")
	executar("init", "--path", diretorio)
	caminhoConfiguracao := filepath.Join(diretorio, "migratex.yaml")
	for _, caminho := range []string{caminhoConfiguracao, filepath.Join(diretorio, ".gitignore")} {
		arquivo, erro := os.OpenFile(caminho, os.O_APPEND|os.O_WRONLY, 0)
		if erro != nil {
			teste.Fatal(erro)
		}
		_, erro = arquivo.WriteString("# custom\n")
		if erroAoFechar := arquivo.Close(); erro != nil || erroAoFechar != nil {
			teste.Fatal(erro, erroAoFechar)
		}
	}
	if !strings.Contains(executar("init", "--path", diretorio), "already initialized") {
		teste.Fatal("init não preservou o projeto")
	}
	for _, caminho := range []string{caminhoConfiguracao, filepath.Join(diretorio, ".gitignore")} {
		conteudo, erro := os.ReadFile(caminho)
		if erro != nil || !bytes.Contains(conteudo, []byte("# custom")) {
			teste.Fatal(caminho, erro)
		}
	}
	for _, destino := range []string{filepath.Join(diretorio, "migrations"), teste.TempDir()} {
		argumentos := []string{"create", "users", "--config", caminhoConfiguracao}
		if filepath.Base(destino) != "migrations" {
			argumentos = append(argumentos, "--path", destino)
		}
		saida := executar(argumentos...)
		pares, erro := migration.Descobrir(destino)
		if erro != nil || len(pares) != 1 || !strings.Contains(saida, pares[0].ArquivoDown) {
			teste.Fatal(saida, erro)
		}
	}
	if !strings.Contains(executar("version"), runtime.Version()) {
		teste.Fatal("versão do Go ausente")
	}
}

func TestMensagensDeErro(teste *testing.T) {
	diretorio := teste.TempDir()
	caminho := filepath.Join(diretorio, "invalido.yaml")
	if erro := os.WriteFile(caminho, []byte("execution:\n  timeout: invalido\n"), 0600); erro != nil {
		teste.Fatal(erro)
	}
	for _, caso := range []struct {
		argumentos []string
		trecho     string
	}{
		{[]string{"criar"}, "comando desconhecido"},
		{[]string{"init", "extra"}, "não aceita argumentos"},
		{[]string{"create"}, "nome de migration"},
		{[]string{"create", "usuarios", "--opcao"}, "opção desconhecida: --opcao"},
		{[]string{"create", "usuarios", "--config"}, "informe um valor para a opção --config"},
		{[]string{"create", "usuarios", "--config", filepath.Join(diretorio, "ausente")}, "caminho não encontrado"},
		{[]string{"create", "usuarios", "--config", caminho}, "linha 2: execution.timeout"},
	} {
		raiz := NovoComandoRaiz()
		var saida bytes.Buffer
		raiz.SetErr(&saida)
		raiz.SetOut(&saida)
		raiz.SetArgs(caso.argumentos)
		erro := raiz.Execute()
		if erro == nil || !strings.Contains(MensagemErro(erro), caso.trecho) || saida.Len() != 0 {
			teste.Errorf("argumentos %v: esperado %q, erro %v, saída %q", caso.argumentos, caso.trecho, erro, saida.String())
		}
	}
}
