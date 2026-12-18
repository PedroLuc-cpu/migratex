package studio

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSeriePermitida(t *testing.T) {
	b := Backup{Versao: "9.3.25", Formato: "custom", Validacao: "Valid"}
	if ValidarPapel("origem", "9.3", b) != nil {
		t.Fatal("legado")
	}
	for _, v := range []string{"17", "9", "9.4", "9.3 --privileged", "latest", "19beta1"} {
		if ValidarPapel("origem", v, b) == nil {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"16", "latest", "18/../../", "19beta1"} {
		if ValidarPapel("destino", v, b) == nil {
			t.Fatal(v)
		}
	}
	lista := catalogoLocal("postgres:20beta1 postgres:20-trixie postgres:17-bookworm postgres:17")
	if lista[0].Imagem != "postgres:20-trixie" || lista[3].Imagem != "postgres:17-bookworm" {
		t.Fatal(lista)
	}
}
func testarAmbiente(t *testing.T, ctx context.Context, papel, serie, p string, b Backup, sql, esperado string) {
	t.Helper()
	r := Referencia{ID: rand.Text()}
	v, e := Preparar(ctx, papel, serie, p, b, func(s string) { t.Log(s) }, Retencao{r.ID, func(id string) error { r.Container = id; return nil }})
	if e != nil || Serie(v) != serie {
		t.Fatal(v, e)
	}
	defer func() {
		limpar, fim := context.WithTimeout(context.Background(), 30*time.Second)
		defer fim()
		if _, e := r.Controlar(limpar, "remover"); e != nil {
			t.Error(e)
		}
	}()
	if b.Formato == "custom" && serie == "9.3" {
		simularArquivo(t, ctx, r, v, p, b)
	}
	for _, acao := range []string{"estado", "parar", "iniciar"} {
		estado, e := r.Controlar(ctx, acao)
		if e != nil || (acao == "parar" && estado != "Stopped") || (acao != "parar" && estado != "Available") {
			t.Fatal(acao, estado, e)
		}
	}
	a, _, e := r.localizar(ctx)
	if e != nil {
		t.Fatal(e)
	}
	banco := "analise"
	if b.Formato == "PGDATA" {
		banco = "postgres"
	}
	perfil, erro := r.perfil(ctx, banco, v, papel == "destino")
	if erro != nil || perfil.Encoding == "" || len(perfil.Instaladas) == 0 || papel == "destino" && len(perfil.Disponiveis) == 0 {
		t.Fatalf("perfil %s %s: %v", papel, v, erro)
	}
	saida, e := a.executar(ctx, "psql", "-XAt", "-h", "/tmp", "-d", banco, "-c", sql)
	if e != nil || strings.TrimSpace(string(saida)) != esperado {
		t.Fatal(string(saida), e)
	}
}
func TestAmbientesDestino(t *testing.T) {
	if os.Getenv("MIGRATEX_STUDIO_E2E") != "1" {
		t.Skip("requer Docker e imagens PostgreSQL 17 e 18")
	}
	for _, v := range []string{"17", "18"} {
		testarAmbiente(t, t.Context(), "destino", v, "inexistente", Backup{}, "SELECT count(*) FROM pg_tables WHERE schemaname='public'", "0")
	}
}
