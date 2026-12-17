package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"github.com/pedroluc-cpu/migratex/internal/config"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

const admin = "token-de-testes-administrativos-01"
const leitura = "token-de-testes-somente-leitura-02"

func ambiente(t *testing.T) http.Handler { return instancia(t).Rotas(t.TempDir()) }
func instancia(t *testing.T) *Servidor {
	ctx, fim := context.WithCancel(t.Context())
	s, erro := Abrir(ctx, t.TempDir(), admin, leitura, strings.Repeat("ab", 32))
	if erro != nil {
		t.Fatal(erro)
	}
	t.Cleanup(func() { fim(); s.Fechar() })
	return s
}
func requisicao(t *testing.T, h http.Handler, metodo, rota, token string, v any, codigo int) []byte {
	t.Helper()
	dados, erro := json.Marshal(v)
	if erro != nil {
		t.Fatal(erro)
	}
	r := httptest.NewRequest(metodo, "http://127.0.0.1:8790/api/"+rota, bytes.NewReader(dados))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != codigo {
		t.Fatalf("%s esperado %d recebido %d %s", rota, codigo, w.Code, w.Body.String())
	}
	return w.Body.Bytes()
}
func TestPermissoesECofre(t *testing.T) {
	h := ambiente(t)
	requisicao(t, h, "GET", "connections", "", nil, 401)
	requisicao(t, h, "POST", "connections", leitura, nil, 403)
	requisicao(t, h, "GET", "audit", leitura, nil, 403)
	r := httptest.NewRequest("GET", "http://127.0.0.1:8790/api/connections", nil)
	r.Header.Set("Origin", "https://externo")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	pasta := t.TempDir()
	s, e := Abrir(t.Context(), pasta, admin, leitura, strings.Repeat("ab", 32))
	if e != nil {
		t.Fatal(e)
	}
	h = s.Rotas(t.TempDir())
	dados := map[string]any{"Nome": "dev", "Usuario": "teste", "Banco": "base", "Senha": "segredo-teste", "Esquema": "public", "Papel": "Ambos", "Host": "127.0.0.1", "Porta": 5432, "SSL": "disable"}
	var c Conexao
	if json.Unmarshal(requisicao(t, h, "POST", "connections", admin, dados, 200), &c) != nil {
		t.Fatal("cadastro")
	}
	var segredo []byte
	if s.db.QueryRow("SELECT segredo FROM conexoes").Scan(&segredo) != nil || bytes.Contains(segredo, []byte("segredo-teste")) {
		t.Fatal("senha em claro")
	}
	if bytes.Contains(requisicao(t, h, "GET", "connections", leitura, nil, 200), []byte("segredo-teste")) {
		t.Fatal("resposta insegura")
	}
	requisicao(t, h, "POST", "operations", admin, Pedido{Origem: c.ID, Tipo: "down"}, 400)
	requisicao(t, h, "DELETE", "connections/"+c.ID, admin, nil, 409)
	dados["Senha"] = ""
	dados["Host"] = "127.0.0.2"
	requisicao(t, h, "PUT", "connections/"+c.ID, admin, dados, 400)
	s.Fechar()
	if _, erro := Abrir(t.Context(), pasta, admin, leitura, strings.Repeat("cd", 32)); erro == nil {
		t.Fatal("chave inválida aceita")
	}
}
func TestWebPostgres(t *testing.T) {
	if os.Getenv("MIGRATEX_WEB_E2E") != "1" {
		t.Skip("defina MIGRATEX_WEB_E2E=1 para iniciar PostgreSQL descartável")
	}
	t.Chdir(t.TempDir())
	if os.WriteFile("migratex.yaml", []byte(config.Modelo), 0600) != nil || os.Mkdir("migrations", 0700) != nil {
		t.Fatal("preparo")
	}
	nome := "mxweb-" + strings.ToLower(rand.Text())
	senha := rand.Text()
	docker := func(args ...string) string {
		t.Helper()
		dados, erro := exec.Command("docker", args...).CombinedOutput()
		if erro != nil {
			t.Fatalf("docker %s: %s", args[0], dados)
		}
		return strings.TrimSpace(string(dados))
	}
	docker("run", "--rm", "-d", "--name", nome, "-e", "POSTGRES_PASSWORD="+senha, "-p", "127.0.0.1::5432", "postgres:17-bookworm")
	defer docker("rm", "-f", nome)
	porta := strings.Split(docker("port", nome, "5432/tcp"), ":")[1]
	n, _ := strconv.Atoi(porta)
	ctx := t.Context()
	var banco *pgx.Conn
	for i := 0; i < 40; i++ {
		b, erro := pgx.Connect(ctx, "postgres://postgres:"+senha+"@127.0.0.1:"+porta+"/postgres?sslmode=disable")
		if erro == nil {
			banco = b
			break
		}
		time.Sleep(time.Second)
	}
	if banco == nil {
		t.Fatal("postgres indisponível")
	}
	defer banco.Close(ctx)
	if _, erro := banco.Exec(ctx, "create schema outro;create table public.itens(id integer, nome text); create table outro.itens(id integer);insert into public.itens values(1,'teste')"); erro != nil {
		t.Fatal(erro)
	}
	servico := instancia(t)
	h := servico.Rotas(t.TempDir())
	perfil := func(nome, esquema string) string {
		var c Conexao
		dados := map[string]any{"Nome": nome, "Usuario": "postgres", "Banco": "postgres", "Senha": senha, "Esquema": esquema, "Papel": "Ambos", "Host": "127.0.0.1", "Porta": n, "SSL": "disable"}
		if json.Unmarshal(requisicao(t, h, "POST", "connections", admin, dados, 200), &c) != nil {
			t.Fatal("conexão")
		}
		if !bytes.Contains(requisicao(t, h, "POST", "connections/"+c.ID+"/test", admin, nil, 200), []byte("Disponível")) {
			t.Fatal("teste de conexão")
		}
		return c.ID
	}
	a, b := perfil("antigo", "public"), perfil("novo", "outro")
	requisicao(t, h, "GET", "databases/"+a, admin, nil, 200)
	if _, erro := banco.Exec(ctx, "CREATE TABLE public.paginas AS SELECT generate_series(1,53) AS numero"); erro != nil {
		t.Fatal(erro)
	}
	for i, n := range []int{50, 3} {
		p := servico.Pagina(ctx, a, "public", "paginas", i)
		if p.Erro != "" || len(p.Valor.(map[string]any)["Linhas"].([][]any)) != n {
			t.Fatalf("página %d: %+v", i, p)
		}
	}
	if servico.Pagina(ctx, a, "pg_catalog", "pg_authid", 0).Codigo != 404 {
		t.Fatal("acesso ao catálogo interno")
	}
	rodar := func(p Pedido, estado string) Operacao {
		t.Helper()
		var op Operacao
		if json.Unmarshal(requisicao(t, h, "POST", "operations", admin, p, 202), &op) != nil {
			t.Fatal("operação")
		}
		for i := 0; i < 200; i++ {
			time.Sleep(50 * time.Millisecond)
			if json.Unmarshal(requisicao(t, h, "GET", "operations/"+op.ID, admin, nil, 200), &op) != nil {
				t.Fatal("leitura")
			}
			if op.Fim != nil {
				break
			}
		}
		if op.Estado != estado {
			t.Fatalf("%s: %+v", p.Tipo, op)
		}
		if !bytes.HasPrefix(requisicao(t, h, "GET", "operations/"+op.ID+"/events", leitura, nil, 200), []byte("data: ")) {
			t.Fatal("SSE")
		}
		return op
	}
	p := Pedido{Origem: a, Destino: b, Tipo: "comparar", EsquemaOrigem: "public", EsquemaDestino: "outro"}
	op := rodar(p, "Completed")
	p.Tipo = "aplicar"
	p.Confirmacao = "novo"
	p.Plano = op.Resultado.(map[string]any)["Assinatura"].(string)
	rodar(p, "Completed")
	p.Tipo = "transferir"
	p.Tabelas = []string{"itens"}
	rodar(p, "Completed")
	rodar(p, "RecoveryRequired")
	var valor string
	if banco.QueryRow(ctx, "select nome from outro.itens where id=1").Scan(&valor) != nil || valor != "teste" {
		t.Fatal("dados divergentes")
	}
	for direcao, sql := range map[string]string{"up": "create table teste(id int)", "down": "drop table teste"} {
		if erro := os.WriteFile("migrations/20261217090000_teste."+direcao+".sql", []byte(sql), 0600); erro != nil {
			t.Fatal(erro)
		}
	}
	for _, tipo := range []string{"up", "validar", "down"} {
		var m struct {
			Itens []struct{ Versao, Checksum, ChecksumDown string }
		}
		if json.Unmarshal(requisicao(t, h, "GET", "migrations?id="+a, admin, nil, 200), &m) != nil || len(m.Itens) != 1 {
			t.Fatal("leitura de migrations")
		}
		hash := m.Itens[0].Checksum
		if tipo == "down" {
			hash = m.Itens[0].ChecksumDown
		}
		rodar(Pedido{Tipo: tipo, Origem: a, Confirmacao: "antigo", Passos: 1, Versao: m.Itens[0].Versao, Plano: hash}, "Completed")
	}
	requisicao(t, h, "GET", "operations", leitura, nil, 200)
	var resumo Resumo
	if json.Unmarshal(requisicao(t, h, "GET", "dashboard/summary", leitura, nil, 200), &resumo) != nil || resumo.Bancos != 1 || len(resumo.Validacoes) != 1 || resumo.Validacoes[0].Aplicadas != 1 {
		t.Fatal(resumo)
	}
	if erro := os.WriteFile("upgrade.yaml", []byte("servers:\n  antigo: {dsn_env: MX_TESTE, allow_local_plaintext: true}\n  novo: {dsn_env: MX_TESTE_2, allow_local_plaintext: true}\n"), 0600); erro != nil {
		t.Fatal(erro)
	}
	rodar(Pedido{Tipo: "inspecionar", Origem: a}, "Completed")
	plano := rodar(Pedido{Tipo: "planejar", Origem: a, Destino: b, Estrategia: "logical"}, "Completed")
	identificador := plano.Resultado.(map[string]any)["ID"].(string)
	rodar(Pedido{Tipo: "conferir", Origem: a, Destino: b, Plano: identificador}, "Failed")

}
