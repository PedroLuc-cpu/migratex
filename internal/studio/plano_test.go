package studio

import (
	"context"
	"crypto/rand"
	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
	"testing"
	"time"
)

func TestPlanoStudio(t *testing.T) {
	for codigo, formato := range map[string]string{"plain": "SQL", "archive": "directory", "physical": "PGDATA", "redump": "custom"} {
		b := Backup{Nome: "arquivo", Formato: formato, Bytes: 300, SHA256: "original"}
		r := RelatorioRiscos{SHA256: b.SHA256, Estrategia: &Recomendacao{Formato: formato, Automatica: codigo, Alternativas: []Alternativa{{Codigo: codigo, Elegivel: true}}}, Verificacoes: []u.Verificacao{{Resultado: u.Aviso}}}
		p, e := montarPlano(b, r, 500, 1<<30)
		if e != nil || p.Estrategia != codigo || len(p.Etapas) < 3 || (len(p.Bloqueios) > 0) != (codigo == "physical") {
			t.Fatal(p, e)
		}
		p, e = montarPlano(b, r, 500, p.Necessario-1)
		if e != nil || len(p.Bloqueios) == 0 {
			t.Fatal(p, e)
		}
		r.Estrategia.Escolha = "link"
		if _, e = montarPlano(b, r, 500, 1<<30); e == nil {
			t.Fatal("estratégia inválida")
		}
		r.Estrategia.Escolha = "auto"
		r.Verificacoes[0].Resultado = u.Incompativel
		if _, e = montarPlano(b, r, 500, 1<<30); e == nil {
			t.Fatal("incompatibilidade ignorada")
		}
	}
}

func simularArquivo(t *testing.T, ctx context.Context, origem Referencia, v, caminho string, b Backup) {
	t.Helper()
	d := Referencia{ID: rand.Text()}
	versao, e := Preparar(ctx, "destino", "18", "", Backup{}, func(string) {}, Retencao{d.ID, func(id string) error { d.Container = id; return nil }})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		fim, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelar()
		if _, e := d.Controlar(fim, "remover"); e != nil {
			t.Error(e)
		}
	}()
	par := ParAmbientes{origem, d, v, versao}
	r, e := par.Comparar(ctx, b, Analise{}, func(string) {})
	if e != nil {
		t.Fatal(e)
	}
	p, e := par.Simular(ctx, caminho, b, r, func(string) {})
	if e != nil || p.Estrategia != "archive" || len(p.Simulacao) != 3 || len(p.Bloqueios) != 0 {
		t.Fatal(p, e)
	}
	perfil, e := d.perfil(ctx, "analise", versao, true)
	if e != nil || perfil.Relacoes != 0 {
		t.Fatal("destino alterado", e)
	}
	agora := time.Now()
	p.Aprovado = &agora
	if e = par.ExecutarPlano(ctx, p, caminho, b, func(m string) { t.Log(m) }, func() error { return nil }); e != nil {
		t.Fatal(e)
	}
	a, _, e := d.localizar(ctx)
	if e != nil {
		t.Fatal(e)
	}
	saida, e := a.executar(ctx, "psql", "-XAt", "-h", "/tmp", "-d", "analise", "-c", "SELECT id FROM legado")
	if e != nil || string(saida) != "1\n" {
		t.Fatal("registro não restaurado", e)
	}
	if e = par.ExecutarPlano(ctx, p, caminho, b, func(string) {}, func() error { t.Fatal("destino preenchido reservado"); return nil }); e == nil {
		t.Fatal("repetição aceita")
	}
	b.SHA256 = "divergente"
	if _, e = par.Simular(ctx, caminho, b, r, func(string) {}); e == nil {
		t.Fatal("assinatura inválida")
	}
}
