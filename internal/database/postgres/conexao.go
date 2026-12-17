package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pedroluc-cpu/migratex/internal/config"
)

type Sessao struct {
	legado      bool
	auditoria   string
	conexao     *pgx.Conn
	tabela      string
	nome        string
	transacao   bool
	tempoLimite time.Duration
	chave       int64
}

// Não inclua erros brutos do driver: eles podem conter a DSN ou dados do SQL.
func falha(ctx context.Context, operacao string, causa error) error {
	if ctx.Err() != nil || errors.Is(causa, context.DeadlineExceeded) || pgconn.Timeout(causa) {
		if errors.Is(ctx.Err(), context.Canceled) {
			return fmt.Errorf("%s: operação cancelada", operacao)
		}
		return fmt.Errorf("%s: tempo limite excedido", operacao)
	}
	var pg *pgconn.PgError
	if errors.As(causa, &pg) {
		switch pg.Code {
		case "28P01", "28000":
			return fmt.Errorf("%s: autenticação recusada", operacao)
		case "42501":
			return fmt.Errorf("%s: permissão negada", operacao)
		case "42601":
			return fmt.Errorf("%s: sintaxe SQL inválida na posição %d", operacao, pg.Position)
		case "3D000":
			return fmt.Errorf("%s: banco de dados inexistente", operacao)
		}
		return fmt.Errorf("%s: erro PostgreSQL (SQLSTATE %s)", operacao, pg.Code)
	}
	return fmt.Errorf("%s: verifique a conexão e a configuração do PostgreSQL", operacao)
}

func validarTabela(nome string) error {
	valida, _ := regexp.MatchString("^[A-Za-z_][A-Za-z0-9_]{0,62}$", nome)
	if !valida {
		return fmt.Errorf("migrations.table inválida: use um identificador simples de até 63 caracteres")
	}
	return nil
}

// ComSessao mantém a mesma conexão desde o bloqueio até o fim da operação.
func ComSessao(ctx context.Context, configuracao config.Configuracao, operar func(*Sessao) error) (resultado error) {
	return abrir(ctx, configuracao, false, operar)
}

func ComLeitura(ctx context.Context, configuracao config.Configuracao, operar func(*Sessao) error) error {
	return abrir(ctx, configuracao, true, operar)
}

func abrir(ctx context.Context, configuracao config.Configuracao, leitura bool, operar func(*Sessao) error) (resultado error) {
	if configuracao.BancoDeDados.Adaptador != "postgres" {
		return fmt.Errorf("este comando exige database.driver: postgres")
	}
	nome := configuracao.Migracoes.Tabela
	if erro := validarTabela(nome); erro != nil {
		return erro
	}
	limite := configuracao.Execucao.TempoLimite
	conectar, cancelar := context.WithTimeout(ctx, limite)
	defer cancelar()
	conexao, erro := pgx.Connect(conectar, configuracao.BancoDeDados.StringConexao)
	if erro != nil {
		return falha(conectar, "conectar ao PostgreSQL", erro)
	}
	defer func() {
		limpeza, encerrar := context.WithTimeout(context.Background(), limite)
		defer encerrar()
		if erro := conexao.Close(limpeza); erro != nil {
			resultado = errors.Join(resultado, falha(limpeza, "fechar conexão", erro))
		}
	}()
	var esquema string
	if erro := conexao.QueryRow(conectar, "SELECT current_schema()").Scan(&esquema); erro != nil {
		return falha(conectar, "validar conexão e esquema", erro)
	}
	cancelar()
	sessao := &Sessao{auditoria: pgx.Identifier{esquema, nomeAuditoria(nome)}.Sanitize(), conexao: conexao, nome: nome, tabela: pgx.Identifier{esquema, nome}.Sanitize(), transacao: configuracao.Execucao.Transacao, tempoLimite: limite}
	if erro := sessao.bloquear(ctx); erro != nil {
		return erro
	}
	defer func() { resultado = errors.Join(resultado, sessao.liberar()) }()
	if leitura {
		consulta, encerrar := context.WithTimeout(ctx, limite)
		defer encerrar()
		if _, erro := conexao.Exec(consulta, "SET default_transaction_read_only = on"); erro != nil {
			return falha(consulta, "ativar sessão somente leitura", erro)
		}
	}
	if erro := sessao.inicializar(ctx, leitura); erro != nil {
		return erro
	}
	return operar(sessao)
}

func (sessao *Sessao) bloquear(ctx context.Context) error {
	espera, cancelar := context.WithTimeout(ctx, sessao.tempoLimite)
	defer cancelar()
	// Locks consultivos já são isolados por banco. A chave inclui esquema e tabela.
	erro := sessao.conexao.QueryRow(espera, "SELECT pg_catalog.hashtextextended($1::text, 0)", sessao.tabela).Scan(&sessao.chave)
	if erro != nil {
		return falha(espera, "determinar chave do lock", erro)
	}
	_, erro = sessao.conexao.Exec(espera, "SELECT pg_catalog.pg_advisory_lock($1::bigint)", sessao.chave)
	if erro != nil {
		return falha(espera, "adquirir lock do histórico", erro)
	}
	return nil
}

func (sessao *Sessao) liberar() error {
	if sessao.conexao.IsClosed() {
		return nil
	} // O fim da sessão libera o lock no servidor.
	ctx, cancelar := context.WithTimeout(context.Background(), sessao.tempoLimite)
	defer cancelar()
	var liberado bool
	erro := sessao.conexao.QueryRow(ctx, "SELECT pg_catalog.pg_advisory_unlock($1::bigint)", sessao.chave).Scan(&liberado)
	if erro != nil {
		return falha(ctx, "liberar lock do histórico", erro)
	}
	if !liberado {
		return fmt.Errorf("lock do histórico não pertencia mais à sessão")
	}
	return nil
}
