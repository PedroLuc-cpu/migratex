//go:build windows

package desktop

import (
	"bytes"
	"context"
	"github.com/pedroluc-cpu/migratex/internal/api"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPerfilWindows(t *testing.T) {
	pasta := t.TempDir()
	ctx, fim := context.WithCancel(t.Context())
	defer fim()
	s, erro := abrir(ctx, pasta)
	if erro != nil {
		t.Fatal(erro)
	}
	if _, erro = os.Stat(filepath.Join(s.Projeto(), "migratex.yaml")); erro != nil {
		t.Fatal(erro)
	}
	segredo, erro := chave(pasta)
	if erro != nil {
		t.Fatal(erro)
	}
	arquivo, erro := os.ReadFile(filepath.Join(pasta, "chave.dpapi"))
	if erro != nil || bytes.Contains(arquivo, []byte(segredo)) {
		t.Fatal("chave exposta")
	}
	d := Servicos{ctx: ctx, s: s, pasta: pasta}
	pedido := api.EntradaConexao{Perfil: api.Perfil{Nome: "teste", Usuario: "postgres", Banco: "teste", Papel: "Ambos", Esquema: "public", Host: "127.0.0.1", SSL: "disable", Porta: 5432}, Senha: "senha-teste-isolado"}
	r := d.GravarConexao("", pedido)
	if r.Erro != "" {
		t.Fatal(r.Erro)
	}
	id := r.Valor.(api.Conexao).ID
	eventos := make(chan string, 10)
	s.PastaDesktop = "" // Exercita falha local sem consultar um servidor.
	s.Notificar = func(op api.Operacao) { eventos <- op.Estado }
	if r = d.Iniciar(api.Pedido{Tipo: "invalido", Origem: id}); r.Codigo != 400 {
		t.Fatal("tipo aceito")
	}
	if r = d.Iniciar(api.Pedido{Tipo: "inspecionar", Origem: id}); r.Codigo != 202 {
		t.Fatal(r)
	}
	for _, estado := range []string{"Pending", "Running", "Failed"} {
		select {
		case valor := <-eventos:
			if valor != estado {
				t.Fatalf("esperava %s, obtive %s", estado, valor)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("evento ausente")
		}
	}
	if erro = s.Fechar(); erro != nil {
		t.Fatal(erro)
	}
	dados, erro := os.ReadFile(filepath.Join(pasta, "console.db"))
	if erro != nil || bytes.Contains(dados, []byte(pedido.Senha)) {
		t.Fatal("cofre inválido")
	}
	s, erro = abrir(ctx, pasta)
	if erro != nil {
		t.Fatal(erro)
	}
	d.s = s
	if len(d.ListarConexoes().Valor.([]api.Conexao)) != 1 {
		t.Fatal("perfil ausente")
	}
	copia, erro := d.Backup()
	if erro != nil {
		t.Fatal(erro)
	}
	if r := d.ExcluirConexao(id, "teste"); r.Codigo != 200 {
		t.Fatal(r)
	}
	if erro = s.Fechar(); erro != nil {
		t.Fatal(erro)
	}
	dados, erro = os.ReadFile(copia)
	if erro != nil {
		t.Fatal(erro)
	}
	if erro = novoArquivo(filepath.Join(pasta, "restaurar.mxb"), dados); erro != nil {
		t.Fatal(erro)
	}
	s, erro = abrir(ctx, pasta)
	if erro != nil {
		t.Fatal(erro)
	}
	defer s.Fechar()
	if len(s.Conexoes().Valor.([]api.Conexao)) != 1 {
		t.Fatal("falha de restauração")
	}
	dados[0] ^= 1
	if erro = os.WriteFile(copia, dados, 0600); erro != nil {
		t.Fatal(erro)
	}
	if _, erro = validarBackup(copia, segredo); erro == nil {
		t.Fatal("backup corrompido aceito")
	}
}
