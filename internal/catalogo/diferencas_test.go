package catalogo

import "testing"

func TestApenasAdicoesSimples(t *testing.T) {
	d := Objeto{Tipo: "Tabela", Esquema: "public", Nome: "vendas", Colunas: []string{"id integer"}}
	for _, caso := range []struct {
		colunas []string
		passos  int
	}{
		{[]string{"id integer", "nome text"}, 1},
		{[]string{"id integer", "nome text", "ativo boolean NOT NULL"}, 0},
		{[]string{"id integer", "nome text; drop table vendas"}, 0},
		{[]string{"id integer", "nome text DEFAULT 'valor'"}, 0},
		{[]string{"id bigint"}, 0},
		{nil, 0},
	} {
		o := d
		o.Colunas = caso.colunas
		lista := Comparar([]Objeto{o}, []Objeto{d})
		if len(lista) != 1 || len(lista[0].Passos) != caso.passos {
			t.Fatal(caso, lista)
		}
	}
	if lista := Comparar(nil, []Objeto{d}); len(lista) != 1 || len(lista[0].Passos) > 0 {
		t.Fatal("remoção automática")
	}
}
