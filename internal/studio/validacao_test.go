package studio

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func TestAssinaturaPreservaNulosEDuplicatas(t *testing.T) {
	r := resumoLinhas{Hash: sha256.New()}
	linha := "{\"a\":null}\n"
	for _, parte := range []string{linha[:3], linha[3:] + linha} {
		if _, e := r.Write([]byte(parte)); e != nil {
			t.Fatal(e)
		}
	}
	esperado := sha256.Sum256([]byte(linha + linha))
	if r.total != 2 || !bytes.Equal(esperado[:], r.Sum(nil)) {
		t.Fatal("leitura fragmentada incorreta")
	}
}

func TestComparacaoSeparaDivergenciasERessalvas(t *testing.T) {
	base := objetoValidacao{"r", "Financeiro", "itens\"; --", ""}
	origem := retrato{Objetos: []objetoValidacao{base, {"coluna", "Financeiro", "valor", "integer"}, {"i", "Financeiro", "idx", ""}, {"permissões", "Financeiro", "itens", "a"}}}
	destino := retrato{Objetos: []objetoValidacao{base, {"coluna", "Financeiro", "valor", "text"}, {"v", "Financeiro", "v", ""}, {"permissões", "Financeiro", "itens", "b"}}}
	var c Conferencia
	nomes := c.comparar(origem, destino)
	if len(nomes) != 1 || nomes[0] != "\"Financeiro\".\"itens\"\"; --\"" || len(c.Divergencias) != 3 || len(c.Avisos) != 1 {
		t.Fatal(nomes, c)
	}
}

func TestValidacaoExigeAmbientesDoPlano(t *testing.T) {
	if _, e := (ParAmbientes{}).ValidarResultado(t.Context(), PlanoBackup{}, func(string) { t.Fatal("consultou ambiente antes de validar vínculo") }); e == nil {
		t.Fatal("plano inválido aceito")
	}
}
