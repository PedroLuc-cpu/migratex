package studio

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScriptRestrito(t *testing.T) {
	for _, caso := range []struct{ entrada, saida string }{
		{"SELECT 1;", "SELECT 1;"},
		{"-- dump\r\n\\restrict teste\r\nSELECT 2;\r\n\\unrestrict teste\r\n", "SELECT 2;\r\n"},
		{"\\restrict x\n\\unrestrict y\n", ""},
		{"SELECT 1;\n\\restrict a\n\\unrestrict a\n", ""},
	} {
		p := filepath.Join(t.TempDir(), "backup.sql")
		if e := os.WriteFile(p, []byte(caso.entrada), 0600); e != nil {
			t.Fatal(e)
		}
		f, e := os.Open(p)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		r, e := scriptRestrito(f)
		if caso.saida == "" {
			if e == nil {
				t.Fatal("aceitou envelope inválido")
			}
			continue
		}
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		chave, sql, _ := strings.Cut(string(b), "\n")
		if e != nil || !strings.HasPrefix(chave, "\\restrict ") || len(chave) < 30 || sql != caso.saida {
			t.Fatal("conteúdo ou restrição inválida")
		}
	}
}

func TestExtracaoRuntime(t *testing.T) {
	p := t.TempDir()
	nome := filepath.Join(p, "pacote.zip")
	f, e := os.Create(nome)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	if _, e = z.Create("pgsql/bin/../../fora"); e != nil {
		t.Fatal(e)
	}
	if e = errors.Join(z.Close(), f.Close()); e != nil {
		t.Fatal(e)
	}
	destino := filepath.Join(p, "runtime")
	if extrairRuntime(t.Context(), nome, destino) == nil {
		t.Fatal("aceitou caminho inseguro")
	}
	ctx, cancelar := context.WithCancel(t.Context())
	cancelar()
	if !errors.Is(extrairRuntime(ctx, nome, destino), context.Canceled) {
		t.Fatal("ignorou cancelamento")
	}
}
