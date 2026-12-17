package catalogo

import (
	"github.com/jackc/pgx/v5"
	"regexp"
	"slices"
	"strings"
)

type Diferenca struct {
	Nome, Estado    string
	Origem, Destino *Objeto
	Passos          []string
}

func Comparar(origem, destino []Objeto) []Diferenca {
	resultado := []Diferenca{}
	indice := map[string]*Objeto{}
	for i := range destino {
		indice[destino[i].chave()] = &destino[i]
	}
	permitida := regexp.MustCompile("^[a-z_][a-z0-9_]* (integer|bigint|smallint|boolean|text|date|uuid|numeric|timestamp without time zone)$")
	for i := range origem {
		o := &origem[i]
		d := indice[o.chave()]
		delete(indice, o.chave())
		item := Diferenca{Nome: o.chave(), Origem: o, Destino: d, Estado: "Adicionado"}
		if d != nil {
			item.Estado = "Alterado"
			if o.Definicao == d.Definicao && slices.Equal(o.Indices, d.Indices) && slices.Equal(o.Restricoes, d.Restricoes) {
				if slices.Equal(o.Colunas, d.Colunas) {
					item.Estado = "Igual"
				} else if o.Tipo == "Tabela" && len(o.Colunas) > len(d.Colunas) && slices.Equal(d.Colunas, o.Colunas[:len(d.Colunas)]) {
					for _, coluna := range o.Colunas[len(d.Colunas):] {
						if !permitida.MatchString(coluna) {
							item.Passos = nil
							break
						}
						item.Passos = append(item.Passos, "ALTER TABLE ONLY "+pgx.Identifier{d.Esquema, d.Nome}.Sanitize()+" ADD COLUMN "+coluna)
					}
				}
			}
			if item.Estado == "Alterado" && len(item.Passos) == 0 {
				item.Estado = "Revisão manual"
			}
		}
		resultado = append(resultado, item)
	}
	for _, d := range destino {
		if indice[d.chave()] != nil {
			resultado = append(resultado, Diferenca{Nome: d.chave(), Estado: "Removido", Destino: &d})
		}
	}
	slices.SortFunc(resultado, func(a, b Diferenca) int { return strings.Compare(a.Nome, b.Nome) })
	return resultado
}
