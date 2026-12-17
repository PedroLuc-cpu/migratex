package studio

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestConsultaRestrita(t *testing.T) {
	d := Detalhes{Item: Item{Esquema: "espaço", Nome: "A\"B"}, Colunas: []Coluna{{Nome: "x", Legivel: true}}}
	p := Pedido{Limite: 10, Filtros: []Filtro{{"x", "=", "'; DROP TABLE a; --"}}}
	s, _, pos, e := montar(d, p)
	if e != nil || !pos || strings.Contains(s, "DROP") || !strings.Contains(s, `"A""B"`) {
		t.Fatal(s, e)
	}
	for _, v := range []Pedido{{}, {Limite: 101}, {Limite: 2, Inicio: 10001}, {Limite: 2, Ordem: "x;delete"}, {Limite: 1, Filtros: []Filtro{{"x", ";delete", ""}}}} {
		if _, _, _, e := montar(d, v); e == nil {
			t.Fatal(v)
		}
	}
}
func TestInspetor(t *testing.T) {
	if os.Getenv("MIGRATEX_STUDIO_E2E") != "1" {
		t.Skip("requer Docker local")
	}
	ctx := t.Context()
	caminho := filepath.Join(t.TempDir(), "dados.sql")
	sql := `--
-- PostgreSQL database dump
--
CREATE TYPE cor AS ENUM ('azul','verde');
CREATE TABLE pai(id int primary key);
INSERT INTO pai VALUES(1);
CREATE TABLE filhos(id int primary key, pai int REFERENCES pai, nome text, dados jsonb, imagem bytea);
INSERT INTO filhos SELECT i,1,'João'||i,'{}',NULL FROM generate_series(1,1000000) i;
CREATE VIEW visao AS SELECT id FROM filhos;
CREATE MATERIALIZED VIEW mv AS SELECT id FROM pai;
CREATE SEQUENCE seq;
CREATE TABLE livre(texto text);
DO $$BEGIN EXECUTE 'CREATE TABLE larga('||(SELECT string_agg('c'||i||' int',',') FROM generate_series(1,350) i)||')'; END$$;
INSERT INTO livre VALUES(repeat('x',30000)),(NULL);
CREATE FUNCTION f() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RETURN NEW; END$$;
CREATE TRIGGER tg BEFORE INSERT ON pai FOR EACH ROW EXECUTE FUNCTION f();
CREATE PROCEDURE proc() LANGUAGE sql AS $$SELECT 1$$;
DO $$BEGIN FOR i IN 1..1000 LOOP EXECUTE 'CREATE TABLE escala_'||i||'(a int)'; END LOOP; END$$;
-- PostgreSQL database dump complete
`
	if e := os.WriteFile(caminho, []byte(sql), 0600); e != nil {
		t.Fatal(e)
	}
	avisar := func(m string) { t.Log(m) }
	b, e := Importar(ctx, caminho, avisar)
	if e != nil {
		t.Fatal(e)
	}
	r := Referencia{ID: rand.Text()}
	_, e = Restaurar(ctx, caminho, b, avisar, Retencao{r.ID, func(id string) error { r.Container = id; return nil }})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if _, e := r.Controlar(context.Background(), "remover"); e != nil {
			t.Error(e)
		}
	}()
	for _, acao := range []string{"parar", "iniciar", "estado"} {
		estado, e := r.Controlar(ctx, acao)
		if e != nil || (estado == "Available") != (acao != "parar") {
			t.Fatal(acao, estado, e)
		}
	}
	consultar := func(p Pedido) any {
		inicio := time.Now()
		v, e := r.Consultar(ctx, p)
		if e != nil {
			t.Fatal(p, e)
		}
		t.Log(p.Acao, time.Since(inicio))
		return v
	}
	t.Log(consultar(Pedido{Acao: "resumo"}))
	if len(consultar(Pedido{Acao: "inventario"}).(Inventario).Objetos) < 1000 {
		t.Fatal("inventário")
	}
	for _, tipo := range []string{"Tabela", "View", "Materializada", "Sequence", "Trigger", "Função", "Procedure", "Índice", "Tipo", "Restrição", "Schema"} {
		busca := ""
		if tipo == "Tabela" {
			busca = "filhos"
		}
		itens := consultar(Pedido{Acao: "objetos", Tipo: tipo, Busca: busca}).([]Item)
		if len(itens) == 0 {
			t.Fatal(tipo)
		}
		d := consultar(Pedido{Acao: "detalhes", Classe: itens[0].Classe, Objeto: itens[0].ID}).(Detalhes)
		if d.DDL == "" {
			t.Fatal(tipo)
		}
		if tipo != "Tabela" {
			continue
		}
		if len(d.Relacoes) != 1 || len(d.Dependencias) == 0 || len(d.Indices) == 0 {
			t.Fatal(d)
		}
		p := Pedido{Acao: "dados", Classe: d.Classe, Objeto: d.ID, Limite: 3, Desc: true, Filtros: []Filtro{{"id", ">", "12"}, {"imagem", "IS NULL", ""}}}
		var antes, depois runtime.MemStats
		runtime.ReadMemStats(&antes)
		pag := consultar(p).(Pagina)
		runtime.ReadMemStats(&depois)
		t.Logf("Bytes alocados em Go na leitura de 3 linhas entre 1 milhão: %d", depois.TotalAlloc-antes.TotalAlloc)
		if depois.TotalAlloc-antes.TotalAlloc > 32<<20 {
			t.Fatal("leitura excedeu 32 MiB")
		}
		if !pag.Mais || pag.Posicional || *pag.Linhas[0][1] != "1000000" {
			t.Fatal(fmt.Sprint(pag))
		}
		p.Cursor = pag.Cursor
		if *consultar(p).(Pagina).Linhas[0][1] != "999997" {
			t.Fatal("cursor")
		}
		p.Cursor = nil
		p.Filtros = []Filtro{{"id", ">=", "999998"}, {"nome", "CONTAINS", "' OR TRUE --"}}
		if len(consultar(p).(Pagina).Linhas) != 0 {
			t.Fatal("filtro deixou de ser literal")
		}
		p.Filtros[1].Valor = "João"
		if len(consultar(p).(Pagina).Linhas) != 3 {
			t.Fatal("contém")
		}
		p.Filtros = []Filtro{{"id", "<=", "20"}}
		p.Ordem = "nome"
		if !consultar(p).(Pagina).Posicional {
			t.Fatal("ordenação anulável")
		}
	}
	i := consultar(Pedido{Acao: "objetos", Busca: "livre", Tipo: "Tabela"}).([]Item)[0]
	p := Pedido{Acao: "dados", Classe: i.Classe, Objeto: i.ID, Limite: 1}
	pag := consultar(p).(Pagina)
	if !pag.Posicional || !pag.Mais || len(*pag.Linhas[0][1]) != 257 {
		t.Fatal(pag)
	}
	p.Acao = "campo"
	p.Linha = *pag.Linhas[0][0]
	p.Campo = "texto"
	if len(*consultar(p).(*string)) != 16385 {
		t.Fatal("campo")
	}
	larga := consultar(Pedido{Acao: "objetos", Tipo: "Tabela", Busca: "larga"}).([]Item)[0]
	if len(consultar(Pedido{Acao: "detalhes", Classe: "pg_class", Objeto: larga.ID}).(Detalhes).Colunas) != 350 {
		t.Fatal("tabela larga")
	}
	estranho := r
	estranho.ID = rand.Text()
	if estado, e := estranho.Controlar(ctx, "remover"); e == nil || estado != "Unavailable" {
		t.Fatal("outra identidade")
	}
	prazo, fim := context.WithTimeout(ctx, time.Millisecond)
	defer fim()
	if _, e := r.Consultar(prazo, p); e == nil {
		t.Fatal("prazo")
	}
	cancelado, cancelar := context.WithCancel(ctx)
	cancelar()
	if _, e := r.Consultar(cancelado, p); e == nil {
		t.Fatal("cancelamento")
	}
	if _, e := r.Consultar(ctx, Pedido{Acao: "DELETE"}); e == nil {
		t.Fatal("escrita")
	}
}
