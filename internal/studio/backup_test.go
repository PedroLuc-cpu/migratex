package studio

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRejeitaDisfarce(t *testing.T) {
	p := filepath.Join(t.TempDir(), "legado.dump")
	if e := os.WriteFile(p, []byte("SELECT 1;"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := identificar(t.Context(), p); e == nil {
		t.Fatal("SQL sem cabeçalho aceito")
	}
}
func TestFormatosPostgres(t *testing.T) {
	if os.Getenv("MIGRATEX_STUDIO_E2E") != "1" {
		t.Skip("ative MIGRATEX_STUDIO_E2E=1 com Docker local")
	}
	ctx, cancelar := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancelar()
	docker := func(args ...string) string {
		b, e := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	id := docker("run", "--rm", "--network", "none", "-d", "-e", "POSTGRES_HOST_AUTH_METHOD=trust", imagem)
	defer docker("rm", "-f", id)
	for i := 0; i < 60; i++ {
		if exec.CommandContext(ctx, "docker", "exec", id, "pg_isready", "-h", "127.0.0.1", "-U", "postgres").Run() == nil {
			break
		}
		time.Sleep(time.Second)
	}
	docker("exec", id, "psql", "-U", "postgres", "-v", "ON_ERROR_STOP=1", "-c", "CREATE TABLE legado(id serial primary key, nome text);INSERT INTO legado(nome) SELECT 'Nome' FROM generate_series(1,10000);CREATE VIEW resumo AS SELECT id FROM legado;")
	for _, formato := range []string{"c", "p", "t", "d"} {
		t.Run(formato, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "legado.bin")
			docker("exec", id, "pg_dump", "-U", "postgres", "-F"+formato, "-f", "/tmp/backup"+formato)
			docker("cp", id+":/tmp/backup"+formato, p)
			avisar := func(s string) { t.Log(s) }
			b, e := Importar(ctx, p, avisar)
			if e != nil || b.Versao == "" || len(b.SHA256) != 64 {
				t.Fatalf("%+v %v", b, e)
			}
			r, e := Analisar(ctx, p, b, Limites{}, avisar)
			if e != nil {
				t.Fatal(e)
			}
			tabela, vinculo := false, false
			for _, o := range r.Objetos {
				if o.Tipo == "TABLE" && o.Nome == "legado" {
					tabela = true
				}
				if o.Tipo == "VIEW" && len(o.Dependencias) > 0 {
					vinculo = true
				}
			}
			if !tabela || !vinculo {
				t.Fatalf("análise %s: %+v", formato, r.Objetos)
			}
			inv, e := Restaurar(ctx, p, b, avisar)
			if e != nil {
				t.Fatal(e)
			}
			achou := false
			for _, o := range inv.Objetos {
				if o.Nome == "legado" && o.Tipo == "Tabela" && o.Colunas == 2 && o.Indices == 1 {
					achou = true
				}
			}
			if !achou {
				t.Fatalf("inventário: %+v", inv)
			}
			if formato == "c" {
				conteudo, e := os.ReadFile(p)
				if e != nil {
					t.Fatal(e)
				}
				conteudo[len(conteudo)-1] ^= 1
				if e = os.WriteFile(p, conteudo, 0600); e != nil {
					t.Fatal(e)
				}
				if _, e = Restaurar(ctx, p, b, avisar); e == nil || !strings.Contains(e.Error(), "SHA-256") {
					t.Fatalf("alteração não detectada: %v", e)
				}
				if e = os.Truncate(p, b.Bytes/2); e != nil {
					t.Fatal(e)
				}
				if _, e = Importar(ctx, p, avisar); e == nil {
					t.Fatal("backup incompleto aceito")
				}
			}
		})
	}
}

func TestCancelamentoEIntegridade(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "origem.sql")
	conteudo := []byte("--\n-- PostgreSQL database dump\n--\nSELECT 1;\n-- PostgreSQL database dump complete\n")
	if e := os.WriteFile(caminho, conteudo, 0600); e != nil {
		t.Fatal(e)
	}
	f, e := identificar(t.Context(), caminho)
	if e != nil {
		t.Fatal(e)
	}
	avisar := func(string) {}
	soma, e := f.copiar(t.Context(), io.Discard, avisar)
	if e != nil || soma != fmt.Sprintf("%x", sha256.Sum256(conteudo)) {
		t.Fatal("checksum inesperado")
	}
	ctx, cancelar := context.WithCancel(t.Context())
	cancelar()
	if _, e = f.copiar(ctx, io.Discard, avisar); e == nil {
		t.Fatal("cancelamento ignorado")
	}
	atual, e := os.ReadFile(caminho)
	if e != nil || string(atual) != string(conteudo) {
		t.Fatal("original alterado")
	}
}

func TestFalhaRestauracao(t *testing.T) {
	if os.Getenv("MIGRATEX_STUDIO_E2E") != "1" {
		t.Skip("requer Docker")
	}
	caminho := filepath.Join(t.TempDir(), "falha.sql")
	conteudo := "--\n-- PostgreSQL database dump\n--\nCREATE TABLE teste(id int); SELECT 'valor_privado'::integer;\n-- PostgreSQL database dump complete\n"
	if e := os.WriteFile(caminho, []byte(conteudo), 0600); e != nil {
		t.Fatal(e)
	}
	avisar := func(string) {}
	b, e := Importar(t.Context(), caminho, avisar)
	if e != nil || b.Validacao != "Warning" {
		t.Fatal("validação preliminar", e)
	}
	inv, e := Restaurar(t.Context(), caminho, b, avisar)
	if e == nil || !strings.Contains(e.Error(), "restauração falhou") || strings.Contains(e.Error(), "valor_privado") || len(inv.Objetos) > 0 {
		t.Fatal("resultado inseguro ou incorreto", e)
	}
	atual, e := os.ReadFile(caminho)
	if e != nil || string(atual) != conteudo {
		t.Fatal("original alterado")
	}
}
