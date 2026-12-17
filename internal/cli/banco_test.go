package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/pedroluc-cpu/migratex/internal/migration"
)

func TestLimitesAntesDaConexao(teste *testing.T) {
	for _, argumentos := range [][]string{{"up", "--steps", "0"}, {"down", "--steps", "-1", "--force"}, {"history", "--limit", "0"}} {
		raiz := NovoComandoRaiz()
		raiz.SetArgs(argumentos)
		if erro := raiz.Execute(); erro == nil || !strings.Contains(erro.Error(), "deve ser positivo") {
			teste.Errorf("argumentos %v, erro %v", argumentos, erro)
		}
	}
}

func TestConfirmacao(teste *testing.T) {
	for _, resposta := range []string{"sim\n", "não\n", ""} {
		var saida bytes.Buffer
		erro := confirmar(teste.Context(), strings.NewReader(resposta), &saida, 3)
		if (erro == nil) != (resposta == "sim\n") || !strings.Contains(saida.String(), "3 migrations") {
			teste.Fatal(resposta, erro, saida.String())
		}
	}
	ctx, cancelar := context.WithCancel(teste.Context())
	cancelar()
	if erro := confirmar(ctx, strings.NewReader(""), &bytes.Buffer{}, 2); erro == nil {
		teste.Fatal("confirmação aceita após cancelamento")
	}
}

func TestRelatorios(teste *testing.T) {
	var saida bytes.Buffer
	plano := []migration.Etapa{{Migracao: migration.Migracao{Versao: "20261217090000", Nome: "usuarios"}, Aplicada: true}, {Migracao: migration.Migracao{Versao: "20261217090001", Nome: "pedidos"}}}
	if erro := exibirEstado(&saida, plano); erro != nil {
		teste.Fatal(erro)
	}
	for _, trecho := range []string{"Versão atual: 20261217090000", "APPLIED", "PENDING", "Aplicadas: 1 | Pendentes: 1"} {
		if !strings.Contains(saida.String(), trecho) {
			teste.Fatal(saida.String())
		}
	}
	saida.Reset()
	if erro := exibirHistorico(&saida, []migration.Registro{{Nome: "pedidos", TempoMS: 42, Sucesso: true}}); erro != nil || !strings.Contains(saida.String(), "42 ms") || !strings.Contains(saida.String(), "SUCESSO") {
		teste.Fatal(erro, saida.String())
	}
}

func TestOpcoesDeRecuperacao(teste *testing.T) {
	for _, caso := range []struct {
		argumentos []string
		trecho     string
	}{
		{[]string{"repair", "--mark-applied", "--mark-rolled-back", "--force"}, "escolha apenas"},
		{[]string{"baseline", "--version="}, "não pode ser vazia"},
		{[]string{"validate", "--strict", "--config", "arquivo-inexistente.yaml"}, "ler a configuração"},
		{[]string{"repair", "--version", "20261217090000", "--force", "--config", "arquivo-inexistente.yaml"}, "ler a configuração"},
	} {
		raiz := NovoComandoRaiz()
		raiz.SetArgs(caso.argumentos)
		if erro := raiz.Execute(); erro == nil || !strings.Contains(erro.Error(), caso.trecho) {
			teste.Fatal(caso.argumentos, erro)
		}
	}
}
