package postgres

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pedroluc-cpu/migratex/internal/migration"
)

func TestIntegracaoSeguranca(teste *testing.T) {
	configuracao := bancoIsolado(teste)
	ctx := teste.Context()
	banco, erro := pgx.Connect(ctx, configuracao.BancoDeDados.StringConexao)
	if erro != nil {
		teste.Fatal(erro)
	}
	defer func() {
		if erro := banco.Close(context.Background()); erro != nil {
			teste.Error(erro)
		}
	}()
	conferir := func(expressao string) {
		teste.Helper()
		var ok bool
		if erro := banco.QueryRow(ctx, "SELECT "+expressao).Scan(&ok); erro != nil || !ok {
			teste.Fatalf("%s: %v", expressao, erro)
		}
	}
	executarSQL := func(sql string) {
		teste.Helper()
		if _, erro := banco.Exec(ctx, sql); erro != nil {
			teste.Fatal(erro)
		}
	}
	gravar := func(caminho, sql string) {
		teste.Helper()
		if erro := os.WriteFile(caminho, []byte(sql), 0600); erro != nil {
			teste.Fatal(erro)
		}
	}
	criar := func(i int, nome, sql string) migration.Migracao {
		teste.Helper()
		par, erro := migration.Criar(configuracao.Migracoes.Diretorio, nome, time.Unix(1700000000+int64(i), 0))
		if erro != nil {
			teste.Fatal(erro)
		}
		gravar(par.ArquivoUp, sql)
		gravar(par.ArquivoDown, "DROP TABLE "+nome)
		return par
	}
	aceitar := func(context.Context, string) error { return nil }
	politica := migration.Politica{}
	rodar := func(acao, versao, destino, esperado string) {
		teste.Helper()
		abrir := ComSessao
		if acao == "validate" {
			abrir = ComLeitura
		}
		erro := abrir(ctx, configuracao, func(sessao *Sessao) error {
			motor := migration.Motor{Sessao: sessao, TempoLimite: configuracao.Execucao.TempoLimite, Diretorio: configuracao.Migracoes.Diretorio, Seguranca: politica}
			switch acao {
			case "validate":
				_, erro := motor.Validar(ctx, false)
				return erro
			case "up", "recusar", "down":
				_, erro := motor.Executar(ctx, migration.Operacao{Reverter: acao == "down", Confirmar: func(context.Context, int) error {
					if acao == "recusar" {
						return fmt.Errorf("recusado")
					}
					return nil
				}})
				return erro
			default:
				_, erro := motor.Ajustar(ctx, migration.Pedido{Baseline: acao == "baseline", Versao: versao, Destino: destino, Confirmar: aceitar})
				return erro
			}
		})
		if esperado == "" && erro != nil || esperado != "" && (erro == nil || !strings.Contains(erro.Error(), esperado)) {
			teste.Fatalf("%s: esperado %q, recebido %v", acao, esperado, erro)
		}
	}
	rodar("validate", "", "", "ausente")
	conferir("to_regclass('historico_teste') IS NULL")
	primeira := criar(1, "legado", "CREATE TABLE legado(id int)")
	segunda := criar(2, "item", "SELECT 1/0")
	rodar("baseline", "19000101000000", "", "inexistente")
	conferir("NOT EXISTS(SELECT FROM historico_teste)")
	rodar("baseline", primeira.Versao, "", "")
	conferir("to_regclass('legado') IS NULL AND (SELECT execution_type='baseline' AND execution_status='applied' AND length(checksum_down)=64 FROM historico_teste)")
	rodar("baseline", "", "", "vazio")
	rodar("validate", "", "", "")
	gravar(primeira.ArquivoUp, "CREATE TABLE legado(id int) ")
	rodar("validate", "", "", "checksum UP")
	rodar("repair", primeira.Versao, migration.Aplicada, "checksum UP")
	gravar(primeira.ArquivoUp, "CREATE TABLE legado(id int)")
	rodar("up", "", "", "executar SQL")
	conferir("(SELECT count(*)=1 FROM historico_teste)")
	configuracao.Execucao.Transacao = false
	rodar("up", "", "", "alterações parciais")
	conferir("EXISTS(SELECT FROM historico_teste WHERE name='item' AND execution_status='dirty' AND NOT success AND direction='UP' AND error_message<>'')")
	for _, acao := range []string{"up", "down", "validate"} {
		rodar(acao, "", "", "dirty")
	}
	rodar("repair", "19000101000000", migration.Aplicada, "inexistente")
	rodar("repair", segunda.Versao, migration.Pendente, "")
	conferir("NOT EXISTS(SELECT FROM historico_teste WHERE name='item')")
	rodar("repair", segunda.Versao, migration.Pendente, "")
	gravar(segunda.ArquivoUp, "CREATE TABLE item(id int)")
	gravar(segunda.ArquivoDown, "SELECT 1/0")
	rodar("up", "", "", "")
	rodar("down", "", "", "dirty")
	conferir("to_regclass('item') IS NOT NULL AND EXISTS(SELECT FROM historico_teste WHERE direction='DOWN' AND execution_status='dirty')")
	rodar("repair", "", migration.Aplicada, "")
	rodar("repair", segunda.Versao, migration.Aplicada, "")
	conferir("EXISTS(SELECT FROM historico_teste WHERE name='item' AND execution_type='repair' AND success AND execution_status='applied')")
	conferir("(SELECT count(*)=3 FROM " + nomeAuditoria(configuracao.Migracoes.Tabela) + ")")

	criar(3, "remover", "DROP TABLE item")
	politica.Bloquear = true
	rodar("up", "", "", "bloqueada")
	politica.Bloquear = false
	rodar("recusar", "", "", "recusado")
	conferir("to_regclass('item') IS NOT NULL")
	rodar("up", "", "", "")
	conferir("to_regclass('item') IS NULL")
	rodar("validate", "", "", "")
	erro = ComSessao(ctx, configuracao, func(_ *Sessao) error {
		concorrente := configuracao
		concorrente.Execucao.TempoLimite = time.Second
		falha := ComSessao(ctx, concorrente, func(sessao *Sessao) error {
			motor := migration.Motor{Sessao: sessao, Diretorio: configuracao.Migracoes.Diretorio, TempoLimite: time.Second}
			_, erro := motor.Ajustar(ctx, migration.Pedido{Versao: segunda.Versao, Destino: migration.Pendente, Confirmar: aceitar})
			return erro
		})
		if falha == nil || !strings.Contains(falha.Error(), "adquirir lock") {
			return fmt.Errorf("repair concorrente: %v", falha)
		}
		return nil
	})
	if erro != nil {
		teste.Fatal(erro)
	}
	rodar("validate", "", "", "")

	// Reproduz uma tabela da Etapa 2 com os dados reais do primeiro registro.
	executarSQL("CREATE TABLE antigo (LIKE historico_teste INCLUDING ALL); ALTER TABLE antigo DROP COLUMN execution_type,DROP COLUMN execution_status,DROP COLUMN direction,DROP COLUMN started_at,DROP COLUMN error_message; INSERT INTO antigo SELECT version,name,checksum,checksum_down,applied_at,execution_time_ms,success FROM historico_teste WHERE name='legado'")
	configuracao.Migracoes.Tabela = "antigo"
	rodar("validate", "", "", "")
	conferir("NOT EXISTS(SELECT FROM pg_attribute WHERE attrelid='antigo'::regclass AND attname='execution_status')")
	rodar("baseline", "", "", "vazio")
	conferir("EXISTS(SELECT FROM antigo WHERE name='legado' AND execution_status='applied' AND execution_type='migration' AND started_at=applied_at)")
}
