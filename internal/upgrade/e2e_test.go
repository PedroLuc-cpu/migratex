package upgrade_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
)

type laboratorio struct {
	t                  *testing.T
	rede, alvo, origem string
}

func (l laboratorio) docker(args ...string) string {
	l.t.Helper()
	ctx, cancelar := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancelar()
	saida, erro := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if erro != nil {
		l.t.Fatalf("docker %s: %s", args[0], saida)
	}
	return strings.TrimSpace(string(saida))
}
func (l laboratorio) rodar(nome string, args ...string) string {
	l.t.Helper()
	return l.docker(append([]string{"exec", "-u", "postgres", nome}, args...)...)
}
func (l laboratorio) sql(nome, sql string) string {
	l.t.Helper()
	return l.rodar(nome, "psql", "-X", "-At", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", "postgres", "-c", sql)
}
func (l laboratorio) iniciar(nome, imagem string, opcoes ...string) {
	l.t.Helper()
	l.docker(append([]string{"run", "-d", "--name", nome, "--network", l.rede, "-e", "POSTGRES_HOST_AUTH_METHOD=trust", "-e", "POSTGRES_PASSWORD=isolado", "postgres:" + imagem}, opcoes...)...)
	l.t.Cleanup(func() { l.docker("rm", "-f", "-v", nome) })
}

func novoLaboratorio(t *testing.T) laboratorio {
	t.Helper()
	if os.Getenv("MIGRATEX_E2E_BIN") == "" {
		t.Skip("defina MIGRATEX_E2E_BIN com o executável Linux para Docker")
	}
	rede := fmt.Sprintf("mx-%d", time.Now().UnixNano())
	l := laboratorio{t, rede, rede + "-destino", rede + "-origem"}
	l.docker("network", "create", "--internal", rede)
	t.Cleanup(func() { l.docker("network", "rm", rede) })
	return l
}

func (l laboratorio) configurar(texto string) {
	l.t.Helper()
	arquivo := filepath.Join(l.t.TempDir(), "upgrade.yaml")
	if erro := os.WriteFile(arquivo, []byte("state_dir: /tmp/mx\ntimeout: 2m\nservers:\n"+texto), 0644); erro != nil {
		l.t.Fatal(erro)
	}
	l.docker("cp", arquivo, l.alvo+":/tmp/config.yaml")
	l.docker("cp", os.Getenv("MIGRATEX_E2E_BIN"), l.alvo+":/tmp/migrate")
	l.docker("exec", l.alvo, "chmod", "755", "/tmp/migrate")
}
func (l laboratorio) cli(falha bool, args ...string) string {
	l.t.Helper()
	origem := l.origem + ":5432"
	if strings.HasSuffix(l.origem, "-fisica") {
		origem = "127.0.0.1:5433"
	}
	prefixo := []string{"exec", "-u", "postgres", "-e", "MX_ORIGEM=postgres://postgres:isolado@" + origem + "/postgres?sslmode=disable", "-e", "MX_DESTINO=postgres://postgres:isolado@127.0.0.1:5432/postgres?sslmode=disable", l.alvo, "/tmp/migrate", "upgrade", "--config", "/tmp/config.yaml"}
	ctx, cancelar := context.WithTimeout(l.t.Context(), 3*time.Minute)
	defer cancelar()
	cmd := exec.CommandContext(ctx, "docker", append(prefixo, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	saida, erro := cmd.Output()
	if (erro != nil) != falha || bytes.Contains(saida, []byte(":isolado@")) || strings.Contains(stderr.String(), ":isolado@") {
		l.t.Fatalf("%v: %v %s %s", args, erro, stderr.String(), saida)
	}
	if erro != nil {
		return stderr.String()
	}
	return string(saida)
}
func (l laboratorio) executar(estrategia string) u.Operacao {
	l.t.Helper()
	var plano u.Plano
	dados := l.cli(false, "plan", "--source", "antigo", "--target", "novo", "--strategy", estrategia)
	if json.Unmarshal([]byte(dados), &plano) != nil || plano.Bloqueado() {
		l.t.Fatalf("plano bloqueado: %+v", plano.Verificacoes)
	}
	l.cli(false, "check", plano.ID)
	l.cli(true, "execute", plano.ID)
	args := []string{"execute", plano.ID, "--confirm", plano.ID, "--writes-stopped"}
	if estrategia == "physical" {
		args = append(args, "--confirm-stop", plano.ID)
	}
	resposta := l.cli(false, args...)
	id := strings.Fields(resposta)[0]
	l.cli(true, args...)
	var op u.Operacao
	if json.Unmarshal([]byte(l.cli(false, "report", id, "--format", "json")), &op) != nil || !op.Backup.Verificado || op.Estado != u.ComAvisos && op.Estado != u.Concluida {
		l.t.Fatal("operação incompleta")
	}
	l.cli(false, "validate", id)
	l.cli(false, "verify-backup", id)
	return op
}

func TestUpgradeLogico(t *testing.T) {
	for _, par := range [][2]string{{"14-bookworm", "17"}, {"17-bookworm", "18"}, {"9.3", "18"}} {
		t.Run(par[0]+"-para-"+par[1], func(t *testing.T) {
			l := novoLaboratorio(t)
			l.iniciar(l.origem, par[0])
			l.iniciar(l.alvo, par[1]+"-bookworm")
			for _, nome := range []string{l.origem, l.alvo} {
				for i := 0; i < 60; i++ {
					if exec.Command("docker", "exec", nome, "pg_isready", "-h", "127.0.0.1", "-U", "postgres").Run() == nil {
						break
					}
					time.Sleep(time.Second)
				}
			}
			l.sql(l.origem, "CREATE TABLE dados(id serial PRIMARY KEY,valor text); INSERT INTO dados(valor) VALUES ('migração'),('outra'); CREATE VIEW resumo AS SELECT count(*) FROM dados;")
			l.configurar("  antigo: {dsn_env: MX_ORIGEM, allow_local_plaintext: true}\n  novo: {dsn_env: MX_DESTINO, bin_dir: /usr/lib/postgresql/" + par[1] + "/bin, allow_local_plaintext: true}\nchecks:\n  linhas: SELECT count(*)=2 FROM public.dados\n")
			if par[0] == "14-bookworm" {
				l.sql(l.origem, "CREATE FUNCTION aceita(integer) RETURNS boolean LANGUAGE sql IMMUTABLE AS 'SELECT true'; ALTER TABLE dados ADD CHECK (aceita(id)); CREATE OR REPLACE FUNCTION aceita(integer) RETURNS boolean LANGUAGE sql IMMUTABLE AS 'SELECT false'")
				var p u.Plano
				if json.Unmarshal([]byte(l.cli(false, "plan", "--source", "antigo", "--target", "novo")), &p) != nil || p.Bloqueado() {
					t.Fatal(p.Verificacoes)
				}
				l.cli(true, "execute", p.ID, "--confirm", p.ID, "--writes-stopped")
				id := l.rodar(l.alvo, "cat", "/tmp/mx/"+p.ID+".usado")
				var falha u.Operacao
				if json.Unmarshal([]byte(l.cli(false, "status", id)), &falha) != nil || falha.Estado != u.Recuperacao || !falha.Backup.Verificado || l.sql(l.alvo, "SELECT to_regclass('public.dados') IS NULL") != "t" {
					t.Fatalf("falha de restauração sem proteção: %s %s", falha.Estado, falha.Erro)
				}
				l.sql(l.origem, "ALTER TABLE dados DROP CONSTRAINT dados_id_check; DROP FUNCTION aceita(integer)")
			}
			op := l.executar("logical")
			if l.sql(l.alvo, "SELECT count(*) FROM dados") != "2" {
				t.Fatal("dados ausentes")
			}
			l.rodar(l.alvo, "truncate", "-s", "1", op.Backup.Arquivo)
			if !strings.Contains(l.cli(true, "verify-backup", op.ID), "checksum") {
				t.Fatal("backup corrompido aceito")
			}
			l.sql(l.alvo, "UPDATE dados SET valor='alterado' WHERE id=1")
			if !strings.Contains(l.cli(true, "validate", op.ID), "Dados") {
				t.Fatal("divergência não detectada")
			}
		})
	}
}

func TestUpgradeFisico(t *testing.T) {
	l := novoLaboratorio(t)
	l.iniciar(l.origem, "17-bookworm", "sleep", "600")
	l.iniciar(l.alvo, "18-bookworm", "sleep", "600")
	for _, dir := range []string{"/usr/lib/postgresql", "/usr/share/postgresql"} {
		leitor := exec.Command("docker", "cp", l.origem+":"+dir+"/17", "-")
		fluxo, erro := leitor.StdoutPipe()
		if erro != nil {
			t.Fatal(erro)
		}
		if erro := leitor.Start(); erro != nil {
			t.Fatal(erro)
		}
		destino := exec.Command("docker", "cp", "-", l.alvo+":"+dir)
		destino.Stdin = fluxo
		if saida, erro := destino.CombinedOutput(); erro != nil {
			t.Fatalf("%s %s", erro, saida)
		}
		if erro := leitor.Wait(); erro != nil {
			t.Fatal(erro)
		}
	}
	for _, v := range []string{"17", "18"} {
		bin := "/usr/lib/postgresql/" + v + "/bin/"
		dados := "/tmp/pg" + v
		args := []string{bin + "initdb", "-A", "trust", "-D", dados, "--encoding=UTF8", "--locale=C", "--data-checksums"}
		l.rodar(l.alvo, args...)
		if v == "17" {
			l.rodar(l.alvo, bin+"pg_ctl", "-D", dados, "-o", "-p 5433", "-l", "/tmp/17.log", "-w", "start")
			l.rodar(l.alvo, bin+"psql", "-p", "5433", "-c", "ALTER SYSTEM SET port=5433")
			l.rodar(l.alvo, bin+"psql", "-p", "5433", "-c", "CREATE TABLE itens (id int primary key); INSERT INTO itens VALUES(42)")
		} else {
			l.rodar(l.alvo, bin+"pg_ctl", "-D", dados, "-l", "/tmp/18.log", "-w", "start")
		}
	}
	l.origem += "-fisica"
	l.configurar("  antigo: {dsn_env: MX_ORIGEM, bin_dir: /usr/lib/postgresql/17/bin, data_dir: /tmp/pg17, allow_local_plaintext: true}\n  novo: {dsn_env: MX_DESTINO, bin_dir: /usr/lib/postgresql/18/bin, data_dir: /tmp/pg18, allow_local_plaintext: true}\n")
	l.executar("physical")
	if l.sql(l.alvo, "SELECT id FROM itens") != "42" {
		t.Fatal("dados ausentes")
	}
}
