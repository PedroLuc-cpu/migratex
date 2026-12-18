package studio

import (
	"context"
	"errors"
	"fmt"
	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
	"strings"
	"testing"
)

func TestCorrecaoExigeCopiaSemDependencias(t *testing.T) {
	o := perfil{Numero: 90325, Versao: "9.3.25"}
	for i := range 31 {
		o.Oids = append(o.Oids, fmt.Sprintf("public.t%d", i))
	}
	d := perfil{Numero: 170012, Versao: "17.12"}
	b := Backup{Formato: "custom", Versao: "9.3", SHA256: "abc", Bytes: 500}
	f := ferramentas{psql: true, restaurar: true, exportar: true}
	r := avaliarRiscos(o, d, b, Analise{})
	rec := resolver(b, o, d, r, f)
	r.Estrategia = &rec
	if rec.Automatica != "preparar-oids" || rec.Selecionar("archive") == nil || rec.Selecionar("redump") == nil || len(rec.Correcao.Tabelas) != 31 {
		t.Fatal(rec)
	}
	p, e := montarPlano(b, r, 1000, 1<<30)
	if e != nil || len(p.Oids) != 31 || p.Aprovado != nil {
		t.Fatal(p, e)
	}
	o.Dependencias = []string{"public.t0 - view"}
	if resolver(b, o, d, r, f).Automatica != "" {
		t.Fatal("dependência ignorada")
	}
	o.Dependencias = nil
	f.exportar = false
	if resolver(b, o, d, r, f).Automatica != "" {
		t.Fatal("pg_dump ausente")
	}
	f.exportar = true
	r.Verificacoes = append(r.Verificacoes, u.Verificacao{Resultado: u.Incompativel, Item: "Extensão ausente"})
	if resolver(b, o, d, r, f).Automatica != "" {
		t.Fatal("outra incompatibilidade ignorada")
	}
	if _, e = montarPlano(b, r, 1000, 1<<30); e == nil {
		t.Fatal("plano indevido")
	}
}

func TestDiagnosticoDeRestauracao(t *testing.T) {
	if got := detalheRestauracao([]byte("from TOC entry 1201; owner senha\npermission denied token")); got != " · entrada 1201 do catálogo · permissão insuficiente" {
		t.Fatal(got)
	}
}

func TestIndiciosCopiaFragmentada(t *testing.T) {
	ctx, cancelar := context.WithCancel(t.Context())
	defer cancelar()
	s := detectarCopia(ctx)
	for _, parte := range []string{"COPY public.x (id) WITH O", "IDS FROM stdin;\r\n", strings.Repeat("a", 1<<20), "\nCOPY public.y (id) FROM stdin;\n"} {
		if n, e := s.Write([]byte(parte)); e != nil || n != len(parte) || len(s.linha) > 8192 {
			t.Fatal(n, e)
		}
	}
	if s.comOids != 1 {
		t.Fatal(s.comOids)
	}
	cancelar()
	if _, e := s.Write([]byte("COPY")); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
