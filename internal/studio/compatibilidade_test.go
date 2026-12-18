package studio

import (
	"strings"
	"testing"
)

func TestRiscosStudio(t *testing.T) {
	o := perfil{Numero: 90325, Versao: "9.3.25", Encoding: "UTF8", Instaladas: []extensao{{Nome: "extra", Versao: "1"}}}
	d := perfil{Numero: 180007, Versao: "18.7", Encoding: "UTF8"}
	for _, caso := range []struct{ versao, estado string }{{"", "Incompatible"}, {"2", "ManualInterventionRequired"}, {"1", "Warning"}} {
		if caso.versao != "" {
			d.Disponiveis = []extensao{{Nome: "extra", Versao: caso.versao}}
		}
		r := avaliarRiscos(o, d, Backup{Versao: "9.3"}, Analise{})
		if r.Estado != caso.estado {
			t.Fatal(r)
		}
	}
	o.Oids = []string{"public.legado"}
	o.Ctype = "br"
	o.NaoValidadas = 1
	o.Rotinas = 1
	r := avaliarRiscos(o, d, Backup{}, Analise{Objetos: []Entrada{{Owner: "dono"}}})
	for _, nome := range []string{"WITH OIDS", "LC_CTYPE", "Índices e constraints", "Papéis e proprietários", "Objetos SQL", "Versão original"} {
		ok := false
		for _, v := range r.Verificacoes {
			if v.Item == nome && v.Resultado != "Compatible" && strings.TrimSpace(v.Detalhe) != "" {
				ok = true
			}
		}
		if !ok {
			t.Error(nome)
		}
	}
	if r.Estado != "Incompatible" {
		t.Fatal(r)
	}
	o.Oids = nil
	d.Numero = 90326
	if avaliarRiscos(o, d, Backup{}, Analise{}).Estado != "Incompatible" {
		t.Fatal("mesma série")
	}
}
