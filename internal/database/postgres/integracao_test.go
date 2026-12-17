package postgres

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pedroluc-cpu/migratex/internal/config"
	"github.com/pedroluc-cpu/migratex/internal/migration"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func bancoIsolado(teste *testing.T) config.Configuracao {
	teste.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(teste)
	ctx, cancelar := context.WithTimeout(teste.Context(), 3*time.Minute)
	defer cancelar()
	banco, erro := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: "postgres:16-alpine", ExposedPorts: []string{"5432/tcp"},
			Env:        map[string]string{"POSTGRES_PASSWORD": "somente_teste", "POSTGRES_DB": "migratex"},
			WaitingFor: wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(time.Minute),
		}, Started: true})
	if banco != nil {
		testcontainers.CleanupContainer(teste, banco)
	}
	if erro != nil {
		teste.Fatal(erro)
	}
	endereco, erro := banco.PortEndpoint(ctx, "5432/tcp", "")
	if erro != nil {
		teste.Fatal(erro)
	}
	dsn := url.URL{Scheme: "postgres", User: url.UserPassword("postgres", "somente_teste"), Host: endereco, Path: "/migratex", RawQuery: "sslmode=disable"}
	var configuracao config.Configuracao
	configuracao.BancoDeDados.Adaptador = "postgres"
	configuracao.BancoDeDados.StringConexao = dsn.String()
	configuracao.Migracoes.Tabela = "historico_teste"
	configuracao.Migracoes.Diretorio = teste.TempDir()
	configuracao.Execucao.Transacao = true
	configuracao.Execucao.TempoLimite = 10 * time.Second
	return configuracao
}

func TestIntegracaoPostgres(teste *testing.T) {
	configuracao := bancoIsolado(teste)
	ctx := teste.Context()
	verificacao, erro := pgx.Connect(ctx, configuracao.BancoDeDados.StringConexao)
	if erro != nil {
		teste.Fatal(erro)
	}
	defer func() {
		if erro := verificacao.Close(context.Background()); erro != nil {
			teste.Error(erro)
		}
	}()
	verificar := func(tabela string, existe bool, quantidade int) {
		teste.Helper()
		var encontrada bool
		var total int
		erro := verificacao.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL, (SELECT count(*) FROM historico_teste)", tabela).Scan(&encontrada, &total)
		if erro != nil || encontrada != existe || total != quantidade {
			teste.Fatalf("tabela %s existe=%t, histórico=%d, erro=%v", tabela, encontrada, total, erro)
		}
	}
	gravar := func(caminho, sql string) {
		teste.Helper()
		if erro := os.WriteFile(caminho, []byte(sql), 0600); erro != nil {
			teste.Fatal(erro)
		}
	}
	criar := func(indice int, nome, sql string) migration.Migracao {
		teste.Helper()
		par, erro := migration.Criar(configuracao.Migracoes.Diretorio, nome, time.Date(2026, 12, 17, 10, 0, indice, 0, time.UTC))
		if erro != nil {
			teste.Fatal(erro)
		}
		gravar(par.ArquivoUp, sql)
		gravar(par.ArquivoDown, "DROP TABLE "+nome)
		return par
	}
	executar := func(reverter bool, limite, esperado int, trecho string) {
		teste.Helper()
		total := 0
		erro := ComSessao(ctx, configuracao, func(sessao *Sessao) error {
			motor := migration.Motor{Sessao: sessao, Diretorio: configuracao.Migracoes.Diretorio, TempoLimite: configuracao.Execucao.TempoLimite}
			var falha error
			total, falha = motor.Executar(ctx, migration.Operacao{Limite: limite, Reverter: reverter, Confirmar: func(context.Context, int) error { return nil }})
			return falha
		})
		if total != esperado || (trecho == "" && erro != nil) || (trecho != "" && (erro == nil || !strings.Contains(erro.Error(), trecho))) {
			teste.Fatalf("esperado %d e %q, obtido %d e %v", esperado, trecho, total, erro)
		}
	}
	executar(false, 0, 0, "")
	verificar("usuarios", false, 0)
	const inicial = "CREATE TABLE usuarios(id int); DO $$ BEGIN INSERT INTO usuarios VALUES(1); END $$;"
	primeira := criar(1, "usuarios", inicial)
	executar(false, 0, 1, "")
	executar(false, 0, 0, "")
	verificar("usuarios", true, 1)
	gravar(primeira.ArquivoUp, inicial+" ")
	executar(false, 0, 0, "checksum UP divergente")
	gravar(primeira.ArquivoUp, inicial)
	gravar(primeira.ArquivoDown, "DROP TABLE usuarios;")
	executar(true, 1, 0, "checksum DOWN divergente")
	gravar(primeira.ArquivoDown, "DROP TABLE usuarios")
	executar(true, 0, 1, "")
	verificar("usuarios", false, 0)

	segunda := criar(2, "produtos", "CREATE TABLE produtos(id int); SELECT 1/0;")
	criar(3, "pedidos", "CREATE TABLE pedidos(id int)")
	executar(false, 1, 1, "")
	verificar("produtos", false, 1)
	executar(false, 0, 0, segunda.Versao+"_produtos")
	verificar("produtos", false, 1)
	verificar("pedidos", false, 1)
	gravar(segunda.ArquivoUp, "CREATE TABLE produtos(id int)")
	executar(false, 0, 2, "")
	verificar("pedidos", true, 3)

	erro = ComSessao(ctx, configuracao, func(sessao *Sessao) error {
		registros, erro := sessao.Historico(ctx, 1)
		if erro != nil {
			return erro
		}
		if len(registros) != 1 || registros[0].Nome != "pedidos" {
			return fmt.Errorf("histórico incorreto: %v", registros)
		}
		concorrente := configuracao
		concorrente.Execucao.TempoLimite = 500 * time.Millisecond
		erro = ComSessao(ctx, concorrente, func(*Sessao) error { return fmt.Errorf("a segunda sessão entrou na seção crítica") })
		if erro == nil || !strings.Contains(erro.Error(), "adquirir lock") {
			return fmt.Errorf("falha de exclusão mútua: %v", erro)
		}
		return nil
	})
	if erro != nil {
		teste.Fatal(erro)
	}
	executar(true, 2, 2, "")
	verificar("produtos", false, 1)
	verificar("pedidos", false, 1)
	verificar("usuarios", true, 1)
	configuracao.Execucao.Transacao = false
	executar(true, 0, 1, "")
	verificar("usuarios", false, 0)
	// Uma restrição artificial força falha ao concluir o registro após um script válido.
	administrar := func(sql string) {
		teste.Helper()
		if _, erro := verificacao.Exec(ctx, sql); erro != nil {
			teste.Fatal(erro)
		}
	}
	administrar("ALTER TABLE historico_teste ADD CONSTRAINT impedir_registro CHECK (NOT success)")
	configuracao.Execucao.Transacao = true
	executar(false, 1, 0, "atualizar histórico")
	verificar("usuarios", false, 0)
	configuracao.Execucao.Transacao = false
	executar(false, 1, 0, "alterações parciais")
	verificar("usuarios", true, 1)
	executar(false, 0, 0, "dirty")
	administrar("DROP TABLE usuarios")
	administrar("ALTER TABLE historico_teste DROP CONSTRAINT impedir_registro")
	erro = ComSessao(ctx, configuracao, func(sessao *Sessao) error {
		motor := migration.Motor{Sessao: sessao, Diretorio: configuracao.Migracoes.Diretorio, TempoLimite: configuracao.Execucao.TempoLimite}
		_, erro := motor.Ajustar(ctx, migration.Pedido{Versao: primeira.Versao, Destino: migration.Pendente, Confirmar: func(context.Context, string) error { return nil }})
		return erro
	})
	if erro != nil {
		teste.Fatal(erro)
	}
	verificar("usuarios", false, 0)

	// Um DOWN que falha não pode remover o registro nem confirmar o DROP.
	configuracao.Execucao.Transacao = true
	gravar(primeira.ArquivoDown, "DROP TABLE usuarios; SELECT 1/0")
	executar(false, 1, 1, "")
	executar(true, 1, 0, "executar SQL")
	verificar("usuarios", true, 1)
}
