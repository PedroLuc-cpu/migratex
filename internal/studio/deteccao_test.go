package studio

import (
	"archive/tar"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVersoesDoCabecalho(t *testing.T) {
	var b Backup
	b.Gerador = "pg_dump"
	b.lerVersoes([]byte("-- Dumped from database version 9.3.25\n-- Dumped by pg_dump version 17.5\nSET x;\n-- Dumped from database version 99.7"), "SQL")
	if b.Versao != "9.3.25" || b.VersaoGerador != "17.5" {
		t.Fatal(b)
	}
	if terminoSQL([]byte("-- PostgreSQL database dump complete\nSELECT 1;"), "SQL") {
		t.Fatal("marcador interno aceito")
	}
}
func TestTarFisico(t *testing.T) {
	for _, nome := range []string{"base/1/2", "../base/1/2", "/base/1/2", "global/pg_control"} {
		p := filepath.Join(t.TempDir(), "base.sql")
		f, e := os.Create(p)
		if e != nil {
			t.Fatal(e)
		}
		w := tar.NewWriter(f)
		for _, v := range []string{"PG_VERSION", "global/pg_control", nome} {
			if e = w.WriteHeader(&tar.Header{Name: v, Size: 4, Mode: 0600}); e != nil {
				t.Fatal(e)
			}
			if _, e = w.Write([]byte("9.3\n")); e != nil {
				t.Fatal(e)
			}
		}
		if e = w.Close(); e != nil {
			t.Fatal(e)
		}
		if e = f.Close(); e != nil {
			t.Fatal(e)
		}
		b, e := Importar(t.Context(), p, func(string) {})
		if nome != "base/1/2" {
			if e == nil {
				t.Fatal(nome)
			}
			continue
		}
		if e != nil || b.Versao != "9.3" || b.Gerador != "" || b.Formato != "TAR físico" || b.Validacao != "RequiresManualIntervention" {
			t.Fatal(b, e)
		}
		b.Validacao = "Valid"
		if _, e := Restaurar(t.Context(), p, b, func(string) {}); e == nil {
			t.Fatal("restauração física aceita")
		}
	}
}
func TestPostgresLegado(t *testing.T) {
	if os.Getenv("MIGRATEX_STUDIO_E2E") != "1" {
		t.Skip("ative MIGRATEX_STUDIO_E2E com Docker e imagens 9.3 e 18")
	}
	ctx, fim := context.WithTimeout(t.Context(), 4*time.Minute)
	defer fim()
	docker := func(args ...string) string {
		b, e := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	for _, img := range []string{"postgres:9.3", imagem} {
		id := docker("run", "--pull", "never", "--rm", "-d", "--network", "none", "-e", "POSTGRES_HOST_AUTH_METHOD=trust", img)
		defer docker("rm", "-f", id)
		for i := 0; i < 60; i++ {
			if exec.CommandContext(ctx, "docker", "exec", id, "pg_isready", "-h", "127.0.0.1", "-U", "postgres").Run() == nil {
				break
			}
			time.Sleep(time.Second)
		}
		importar := func(arq string) Backup {
			p := filepath.Join(t.TempDir(), "disfarce.bin")
			docker("cp", id+":/tmp/"+arq, p)
			b, e := Importar(ctx, p, func(string) {})
			if e != nil || len(b.SHA256) != 64 {
				t.Fatal(b, e)
			}
			r, e := Analisar(ctx, p, b, Limites{}, func(string) {})
			if e != nil || len(r.Objetos) == 0 {
				t.Fatalf("%s: %v %+v", b.Formato, e, r.Avisos)
			}
			if b.Formato == "PGDATA" && (r.Fisico["Identificador do sistema"] == "" || r.Fisico["Integridade"] != "Verificada por pg_verifybackup") {
				t.Fatalf("%v %v", r.Fisico, r.Avisos)
			}
			if b.Formato == "PGDATA" {
				testarAmbiente(t, ctx, "origem", "18", p, b, "SELECT id FROM fisica", "27")
			}
			if img == "postgres:9.3" && b.Formato != "SQL Cluster" {
				testarAmbiente(t, ctx, "origem", "9.3", p, b, "SELECT id FROM legado", "1")
			}
			t.Log(img, b.Formato, b.Versao, b.VersaoGerador, b.Validacao)
			return b
		}
		if img == imagem {
			docker("exec", id, "psql", "-U", "postgres", "-c", "CREATE TABLE fisica(id int); INSERT INTO fisica VALUES(27)")
			docker("exec", id, "pg_basebackup", "-c", "fast", "-U", "postgres", "-D", "/tmp/base", "-X", "stream")
			b := importar("base")
			if b.Formato != "PGDATA" || b.Versao != "18" || b.Validacao != "RequiresManualIntervention" {
				t.Fatal(b)
			}
			continue
		}
		docker("exec", id, "psql", "-U", "postgres", "-c", "CREATE TABLE legado(id int PRIMARY KEY); INSERT INTO legado VALUES(1)")
		for _, formato := range []string{"p", "c", "t", "d"} {
			docker("exec", id, "pg_dump", "-U", "postgres", "-F"+formato, "-f", "/tmp/"+formato)
			b := importar(formato)
			if formato == "p" {
				if b.Validacao != "Warning" || b.Versao != "" {
					t.Fatal(b)
				}
			} else if !strings.HasPrefix(b.Versao, "9.3") || !strings.HasPrefix(b.VersaoGerador, "9.3") || b.Validacao != "Valid" {
				t.Fatal(b)
			}
		}
		docker("exec", id, "pg_dumpall", "-U", "postgres", "-f", "/tmp/global")
		if b := importar("global"); b.Gerador != "pg_dumpall" || b.Validacao != "RequiresManualIntervention" {
			t.Fatal(b)
		}
	}
}

func TestNaoImportaClusterAtivo(t *testing.T) {
	p := t.TempDir()
	for _, nome := range []string{"PG_VERSION", "postmaster.pid"} {
		if e := os.WriteFile(filepath.Join(p, nome), []byte("18"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := Importar(t.Context(), p, func(string) {}); e == nil || !strings.Contains(e.Error(), "ativo") {
		t.Fatal(e)
	}
}

func TestTriagemSQLLocal(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://invalido")
	p := filepath.Join(t.TempDir(), "legado.tar")
	cabecalho := "--\r\n-- PostgreSQL database dump\r\n--\r\n-- Dumped from database version 9.3.25\r\nSELECT 1;\r\n"
	for _, fim := range []string{"", "-- PostgreSQL database dump complete\r\n--\r\n"} {
		if e := os.WriteFile(p, []byte(cabecalho+fim), 0600); e != nil {
			t.Fatal(e)
		}
		b, e := Importar(t.Context(), p, func(string) {})
		if fim == "" {
			if e == nil || b.Validacao != "Invalid" {
				t.Fatal("dump truncado aceito")
			}
		} else if e != nil || b.Versao != "9.3.25" || b.Formato != "SQL" || b.Validacao != "Warning" {
			t.Fatal(b, e)
		}
	}
}
