package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func analisarTexto(t *testing.T, sql string, global bool) Analise {
	t.Helper()
	c := coletor{limite: Limites{Objetos: 500}, avisar: func(string) {}}
	if e := c.sql(strings.NewReader(sql), global); e != nil {
		t.Fatal(e)
	}
	c.concluir()
	return c.Analise
}
func TestSQLSemExecucao(t *testing.T) {
	r := analisarTexto(t, `/* ; /* CREATE TABLE falso(a int); */ */
CREATE SCHEMA s;
CREATE TABLE s.cliente(id bigint PRIMARY KEY, "nome;completo" varchar(90) UNIQUE, valor numeric(10,2) CHECK(valor>0));
ALTER TABLE ONLY s.cliente OWNER TO "Equipe Dados";
CREATE TABLE s.pedido(id int, cliente bigint);
ALTER TABLE ONLY s.pedido ADD CONSTRAINT fk FOREIGN KEY (cliente) REFERENCES s.cliente(id);
CREATE UNIQUE INDEX ix ON s.pedido(id);
CREATE VIEW s.v AS SELECT * FROM s.pedido WHERE 'a;b'='a;b';
CREATE MATERIALIZED VIEW s.m AS SELECT * FROM s.cliente;
CREATE FUNCTION s.rotina() RETURNS trigger LANGUAGE plpgsql AS $corpo$ BEGIN RAISE NOTICE 'privado;'; RETURN NEW; END; $corpo$;
CREATE PROCEDURE s.p() LANGUAGE SQL AS $$ SELECT 'oculto'; $$;
CREATE TRIGGER tr BEFORE INSERT ON s.pedido FOR EACH ROW EXECUTE FUNCTION s.rotina();
CREATE SEQUENCE s.seq;
CREATE TYPE s.cor AS ENUM ('azul','vermelho');
CREATE EXTENSION hstore;
GRANT SELECT ON TABLE s.cliente TO leitor;
REVOKE ALL ON TABLE s.pedido FROM PUBLIC;
COMMENT ON TABLE s.pedido IS 'privado; CREATE TABLE falso(i int);';
COPY s.cliente (id) FROM stdin;
CREATE TABLE falso(i int);
`+strings.Repeat("x", 200000)+`
\.
CREATE TABLE s.fim(id int);
`, false)
	b, _ := json.Marshal(r)
	for _, segredo := range []string{"privado", "oculto", "falso"} {
		if strings.Contains(string(b), segredo) {
			t.Fatal("vazamento", segredo)
		}
	}
	tipos := map[string]bool{}
	for _, o := range r.Objetos {
		tipos[o.Tipo] = true
		if o.Tipo == "TABLE" && o.Nome == "cliente" && o.Owner != `"Equipe Dados"` {
			t.Fatal(o)
		}
		if o.Nome == "pedido.fk" && len(o.Dependencias) != 4 {
			t.Fatal(o)
		}
		if o.Tipo == "TRIGGER" && len(o.Dependencias) != 2 {
			t.Fatal(o)
		}
		if o.Tipo == "COLUMN" && o.TipoDado == "" {
			t.Fatal(o)
		}
	}
	for _, tipo := range strings.Fields("SCHEMA TABLE COLUMN INDEX VIEW FUNCTION PROCEDURE TRIGGER SEQUENCE TYPE EXTENSION GRANT REVOKE COMMENT CONSTRAINT") {
		if !tipos[tipo] {
			t.Fatal(tipo)
		}
	}
	if !tipos["MATERIALIZED VIEW"] || r.NaoSuportados != 0 || !strings.Contains(string(b), "pedido.fk") || !strings.Contains(string(b), "fim.id") {
		t.Fatal(r)
	}
}
func TestSQLGlobal(t *testing.T) {
	r := analisarTexto(t, `CREATE ROLE admin;
ALTER ROLE admin PASSWORD 'privado';
CREATE DATABASE a;
CREATE DATABASE b;
CREATE TABLESPACE espaco LOCATION '/privado';
\connect a
CREATE TABLE itens(id int);
\connect b
CREATE TABLE itens(id int);
`, true)
	b, _ := json.Marshal(r)
	if r.Bancos != 2 || strings.Contains(string(b), "privado") {
		t.Fatal(r)
	}
	for _, db := range []string{"a", "b"} {
		achou := false
		for _, o := range r.Objetos {
			if o.Banco == db && o.Tipo == "TABLE" {
				achou = true
			}
		}
		if !achou {
			t.Fatal(db)
		}
	}
}
func TestLimitesAnalisador(t *testing.T) {
	for _, sql := range []string{"CREATE TABLE a(x int", "CREATE FUNCTION f() AS $$ ;", "COPY t FROM stdin;\n1\n", "/* aberto", "CREATE TABLE \xff(x int);"} {
		if analisarTexto(t, sql, false).NaoSuportados == 0 {
			t.Fatal(sql)
		}
	}
	r := analisarTexto(t, "SET client_encoding = 'LATIN1';\nCREATE TABLE a\xe7o(id int);", false)
	if len(r.Objetos) != 2 || r.Objetos[0].Nome != "aço" {
		t.Fatal(r)
	}
	r = analisarTexto(t, strings.Repeat("CREATE TABLE t(a int);", 5000), false)
	if len(r.Objetos) != 500 {
		t.Fatal(len(r.Objetos))
	}
}
func TestAssinaturaECancelamento(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sql")
	texto := "--\n-- PostgreSQL database dump\n--\nCREATE TABLE teste(i int);\n-- PostgreSQL database dump complete\n"
	salvar := func(v string) {
		if e := os.WriteFile(p, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	salvar(texto)
	aviso := func(string) {}
	b, e := Importar(t.Context(), p, aviso)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancelar := context.WithCancel(t.Context())
	cancelar()
	if _, e = Analisar(ctx, p, b, Limites{}, aviso); e == nil {
		t.Fatal("cancelamento")
	}
	if _, e = Analisar(t.Context(), p, b, Limites{Bytes: 1}, aviso); e == nil {
		t.Fatal("limite")
	}
	salvar(strings.Replace(texto, "teste", "outro", 1))
	if _, e = Analisar(t.Context(), p, b, Limites{}, aviso); e == nil {
		t.Fatal("assinatura")
	}
}
func TestTOC(t *testing.T) {
	c := coletor{limite: Limites{Objetos: 100}, avisar: func(string) {}}
	e := c.toc(t.Context(), "; dbname: origem\n10; 1 1 TABLE public teste dono\n11; 1 1 VIEW public visao dono\n; depends on: 10 55\n")
	if e != nil || len(c.Objetos) != 2 || c.Objetos[0].Banco != "origem" || strings.Join(c.Objetos[1].Dependencias, ",") != "1,TOC:55" {
		t.Fatal(c.Objetos, e)
	}
}

func TestFisicoSemFerramentaCompativel(t *testing.T) {
	dir := t.TempDir()
	for _, pasta := range []string{"base", "global"} {
		if e := os.Mkdir(filepath.Join(dir, pasta), 0700); e != nil {
			t.Fatal(e)
		}
	}
	for nome, v := range map[string]string{"base/1": "x", "global/pg_control": "x", "PG_VERSION": "9.3", "backup_label": "teste", "tablespace_map": "12345 teste"} {
		if e := os.WriteFile(filepath.Join(dir, nome), []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	aviso := func(string) {}
	b, e := Importar(t.Context(), dir, aviso)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Analisar(t.Context(), dir, b, Limites{Arquivos: 2}, aviso); e == nil {
		t.Fatal("limite de arquivos ignorado")
	}
	r, e := Analisar(t.Context(), dir, b, Limites{}, aviso)
	if e != nil || r.Ferramenta != "" || len(r.Objetos) != 5 {
		t.Fatal(r, e)
	}
	jsonR, _ := json.Marshal(r)
	if !bytes.Contains(jsonR, []byte("WAL local")) {
		t.Fatal("ausência de WAL não sinalizada")
	}
}
func TestLeituraCopyEmFluxo(t *testing.T) {
	bloco := bytes.Repeat([]byte("a"), 1<<20)
	partes := []io.Reader{strings.NewReader("COPY public.itens FROM stdin;\n")}
	for range 64 {
		partes = append(partes, bytes.NewReader(bloco))
	}
	partes = append(partes, strings.NewReader("\n\\.\nCREATE SCHEMA posterior;"))
	c := coletor{limite: Limites{Objetos: 10}, avisar: func(string) {}}
	var antes, depois runtime.MemStats
	runtime.ReadMemStats(&antes)
	e := c.sql(io.MultiReader(partes...), false)
	runtime.ReadMemStats(&depois)
	alocado := depois.TotalAlloc - antes.TotalAlloc
	t.Logf("Alocações Go para COPY de 64 MiB: %d bytes", alocado)
	if e != nil || alocado > 16<<20 || len(c.Objetos) != 1 || c.Objetos[0].Nome != "posterior" {
		t.Fatal(e, c.Objetos)
	}
}
func TestSemMotorLocal(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://invalido")
	c := coletor{avisar: func(string) {}}
	if e := c.arquivoTOC(t.Context(), fonte{}, Backup{}); e == nil {
		t.Fatal("motor remoto aceito")
	}
}
