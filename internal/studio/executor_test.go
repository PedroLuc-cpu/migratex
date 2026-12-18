package studio

import (
	"context"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExecucaoFisicaStudio(t *testing.T) {
	if os.Getenv("MIGRATEX_STUDIO_E2E") != "1" {
		t.Skip("requer imagens PostgreSQL 17 e 18")
	}
	ctx, fim := context.WithTimeout(t.Context(), 5*time.Minute)
	defer fim()
	docker := func(args ...string) string {
		b, e := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	id := docker("run", "--pull", "never", "--rm", "-d", "--network", "none", "-e", "POSTGRES_HOST_AUTH_METHOD=trust", "-e", "POSTGRES_INITDB_ARGS=--locale=C -E UTF8", "postgres:17-bookworm")
	defer docker("rm", "-f", id)
	for i := 0; i < 60; i++ {
		if exec.CommandContext(ctx, "docker", "exec", id, "pg_isready", "-h", "127.0.0.1", "-U", "postgres").Run() == nil {
			break
		}
		time.Sleep(time.Second)
	}
	docker("exec", id, "psql", "-U", "postgres", "-c", "CREATE TABLE fisica(id int primary key);INSERT INTO fisica VALUES(27)")
	docker("exec", id, "pg_basebackup", "-c", "fast", "-U", "postgres", "-D", "/tmp/base", "-X", "stream")
	p := filepath.Join(t.TempDir(), "base")
	docker("cp", id+":/tmp/base", p)
	b, e := Importar(ctx, p, func(string) {})
	if e != nil {
		t.Fatal(e)
	}
	avisar := func(s string) { t.Log(s) }
	criar := func(papel, serie string) (Referencia, string) {
		r := Referencia{ID: rand.Text()}
		v, e := Preparar(ctx, papel, serie, p, b, avisar, Retencao{r.ID, func(id string) error { r.Container = id; return nil }})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() {
			fim, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancelar()
			if _, e := r.Controlar(fim, "remover"); e != nil {
				t.Error(e)
			}
		})
		return r, v
	}
	o, v := criar("origem", "17")
	d, w := criar("destino", "18")
	par := ParAmbientes{o, d, v, w}
	r, e := par.Comparar(ctx, b, Analise{}, avisar)
	if e != nil {
		t.Fatal(e)
	}
	pl, e := par.Simular(ctx, p, b, r, avisar)
	if e != nil || pl.Estrategia != "physical" || len(pl.Bloqueios) != 0 {
		t.Fatal(e, pl.Estrategia, pl.Bloqueios, r.Estrategia)
	}
	agora := time.Now()
	pl.Aprovado = &agora
	if e = par.ExecutarPlano(ctx, pl, p, b, avisar, func() error { return nil }); e != nil {
		t.Fatal(e)
	}
	validacao, err := par.ValidarResultado(ctx, pl, avisar)
	if err != nil || validacao.Estado == "Failed" || validacao.RegistrosDestino != 1 {
		t.Fatal(validacao, err)
	}
	arquivo := filepath.Join(t.TempDir(), "novo.dump")
	if err = d.ExportarResultado(ctx, "postgres", arquivo, avisar); err != nil {
		t.Fatal(err)
	}
	if err = d.ExportarResultado(ctx, "postgres", arquivo, avisar); err == nil {
		t.Fatal("sobrescreveu arquivo")
	}
	docker("exec", d.Container, "psql", "-XAt", "-h", "/tmp", "-d", "postgres", "-c", "UPDATE fisica SET id=28")
	diferente, err := par.ValidarResultado(ctx, pl, avisar)
	if err != nil || diferente.Estado != "Failed" || diferente.RegistrosOrigem != diferente.RegistrosDestino {
		t.Fatal(diferente, err)
	}
	docker("exec", d.Container, "psql", "-XAt", "-h", "/tmp", "-d", "postgres", "-c", "UPDATE fisica SET id=27")
	for _, ref := range []Referencia{o, d} {
		if docker("exec", ref.Container, "psql", "-XAt", "-h", "/tmp", "-d", "postgres", "-c", "SELECT id FROM fisica") != "27" {
			t.Fatal("registro ausente")
		}
	}
}

func TestCatalogoPublicLegado(t *testing.T) {
	const manter = "22; 1259 44 TABLE public pedidos postgres\n23; 2615 45 SCHEMA - public_aux postgres\n"
	lista := []byte("21; 2615 33 SCHEMA - public postgres\n" + manter)
	if !ajustarPublic(lista) || string(lista) != ";1; 2615 33 SCHEMA - public postgres\n"+manter || ajustarPublic(lista) {
		t.Fatal(string(lista))
	}
}
