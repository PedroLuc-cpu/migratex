package api

import (
	"github.com/pedroluc-cpu/migratex/internal/studio"
	"strings"
	"testing"
)

func TestReferenciaDoInspetor(t *testing.T) {
	pasta := t.TempDir()
	abrir := func() *Servidor {
		s, e := Abrir(t.Context(), pasta, admin, leitura, strings.Repeat("bc", 32))
		if e != nil {
			t.Fatal(e)
		}
		s.PastaDesktop = pasta
		return s
	}
	s := abrir()
	if s.Inspecionar(t.Context(), "antigo", studio.Pedido{Acao: "estado"}).Codigo != 404 {
		t.Fatal("workspace anterior à retenção")
	}
	if _, e := s.db.Exec("INSERT INTO ambientes_studio(id,workspace,estado) VALUES ('a','origem','Inspecting')"); e != nil {
		t.Fatal(e)
	}
	if e := s.Fechar(); e != nil {
		t.Fatal(e)
	}
	s = abrir()
	defer s.Fechar()
	resp := s.Inspecionar(t.Context(), "a", studio.Pedido{Acao: "estado"})
	if resp.Valor != "Unavailable" {
		t.Fatal(resp)
	}
	for _, p := range []studio.Pedido{{Acao: "remover", Confirmacao: "origem"}, {Acao: "dados"}, {Acao: "INSERT"}, {Acao: "estado", Tempo: 61}} {
		if r := s.Inspecionar(t.Context(), "a", p); r.Codigo < 400 {
			t.Fatal(r)
		}
	}
	var estado string
	if e := s.db.QueryRow("SELECT estado FROM ambientes_studio WHERE id='a'").Scan(&estado); e != nil || estado != "Unavailable" {
		t.Fatal(e, estado)
	}
}
