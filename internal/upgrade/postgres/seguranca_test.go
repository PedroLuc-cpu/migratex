package postgres

import (
	"context"
	"encoding/json"
	"errors"
	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCompatibilidade(t *testing.T) {
	if principal(90322) != 903 || principal(180001) != 18 || versaoBinario("pg_dump (PostgreSQL) 17.3") != 17 || versaoBinario("inválido") != 0 {
		t.Fatal("versão incorreta")
	}
	o := u.Banco{Numero: 140000, Primario: true, Administrador: true, Cluster: "a", Objetos: map[string]string{"inválidos": "0:"}}
	d := o
	d.Numero = 170000
	d.Vazio = true
	d.Cluster = "b"
	bloqueia := func() bool { return (u.Plano{Verificacoes: compatibilidade(o, d, "logical")}).Bloqueado() }
	if bloqueia() {
		t.Fatal("par válido bloqueado")
	}
	d.Cluster = "a"
	if !bloqueia() {
		t.Fatal("mesmo cluster")
	}
	d.Cluster = "b"
	d.Vazio = false
	if !bloqueia() {
		t.Fatal("sobrescrita")
	}
	d.Vazio = true
	o.Extensoes = map[string]string{"local": "1"}
	if !bloqueia() {
		t.Fatal("extensão ausente")
	}
}
func TestCredenciais(t *testing.T) {
	a := Adaptador{Configuracao{Servidores: map[string]Servidor{"teste": {Variavel: "MX_DSN"}}}}
	t.Setenv("MX_DSN", "postgres://admin:secreto@localhost:5432/db?sslmode=disable")
	if _, erro := a.acesso("teste"); erro == nil || strings.Contains(erro.Error(), "secreto") {
		t.Fatal("DSN insegura")
	}
}
func TestProcessoAuxiliar(t *testing.T) {
	if os.Args[len(os.Args)-2] != "--" {
		return
	}
	if os.Args[len(os.Args)-1] == "aguarde" {
		time.Sleep(time.Minute)
	}
	println("segredo")
	os.Stdout.WriteString("teste")
	os.Exit(9)
}
func TestProcessos(t *testing.T) {
	dir, falha := filepath.EvalSymlinks(t.TempDir())
	if falha != nil {
		t.Fatal(falha)
	}
	ctx := t.Context()
	op := new(u.Operacao)
	if _, erro := caminho(dir, "pg_dump"); erro == nil {
		t.Fatal("binário ausente")
	}
	if _, erro := caminho(dir, "cmd"); erro == nil {
		t.Fatal("comando arbitrário")
	}
	if erro := verificarDump(ctx, dir, dir, op); erro == nil {
		t.Fatal("backup ausente")
	}
	nome := "pg_dump"
	if runtime.GOOS == "windows" {
		nome += ".exe"
	}
	bin, erro := os.ReadFile(os.Args[0])
	if erro != nil {
		t.Fatal(erro)
	}
	if erro = os.WriteFile(filepath.Join(dir, nome), bin, 0700); erro != nil {
		t.Fatal(erro)
	}
	_, erro = processo(ctx, dir, dir, "pg_dump", nil, op, "-test.run=TestProcessoAuxiliar", "--", "erro")
	dados, _ := json.Marshal(op)
	if erro == nil || strings.Contains(erro.Error()+string(dados), "segredo") || len(op.Processos) != 1 || op.Processos[0].Codigo != 9 || op.Processos[0].BytesErro == 0 || op.Processos[0].BytesSaida == 0 {
		t.Fatalf("%+v %v", op.Processos, erro)
	}
	prazo, cancelar := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancelar()
	if _, erro = processo(prazo, dir, dir, "pg_dump", nil, op, "-test.run=TestProcessoAuxiliar", "--", "aguarde"); !errors.Is(erro, context.DeadlineExceeded) {
		t.Fatal(erro)
	}
}
