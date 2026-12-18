package studio

import (
	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
	"testing"
)

func TestEstrategiaStudio(t *testing.T) {
	f := ferramentas{true, true, true, true}
	r := RelatorioRiscos{Estado: string(u.Aviso), Verificacoes: []u.Verificacao{{Item: "locale", Resultado: u.Aviso}}}
	o, d := perfil{Numero: 90325, Bancos: 1}, perfil{Numero: 180007}
	for _, caso := range []struct{ formato, esperada string }{
		{"SQL", "plain"}, {"custom", "archive"}, {"directory", "archive"}, {"tar", "archive"}, {"SQL Cluster", ""}, {"TAR físico", ""}, {"outro", ""},
	} {
		rec := resolver(Backup{Formato: caso.formato}, o, d, r, f)
		if rec.Automatica != caso.esperada || rec.Selecionar("physical") == nil || rec.Selecionar("link") == nil {
			t.Fatal(rec)
		}
		if caso.esperada != "" && (rec.Selecionar("redump") != nil || rec.Selecionar("auto") != nil) {
			t.Fatal(rec)
		}
	}
	b := Backup{Formato: "PGDATA"}
	o.Numero = 180007
	d.Numero = 190000
	if rec := resolver(b, o, d, r, f); rec.Automatica != "physical" || len(rec.Pendencias) == 0 {
		t.Fatal(rec)
	}
	f.fisica = false
	if rec := resolver(b, o, d, r, f); rec.Automatica != "redump" || rec.Selecionar("physical") == nil {
		t.Fatal(rec)
	}
	f.exportar = false
	if rec := resolver(b, o, d, r, f); rec.Automatica != "" || rec.Selecionar("auto") == nil {
		t.Fatal(rec)
	}
	f.fisica = true
	r.Verificacoes[0].Resultado = u.Incompativel
	if rec := resolver(b, o, d, r, f); rec.Automatica != "" || rec.Selecionar("physical") == nil {
		t.Fatal(rec)
	}
	r.Verificacoes[0].Resultado = u.Manual
	d.Numero = o.Numero
	if rec := resolver(b, o, d, r, f); rec.Automatica != "" {
		t.Fatal(rec)
	}
}
