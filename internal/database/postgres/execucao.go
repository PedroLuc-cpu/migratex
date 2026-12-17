package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pedroluc-cpu/migratex/internal/migration"
)

func (sessao *Sessao) Executar(ctx context.Context, etapa migration.Etapa, reverter bool) (resultado error) {
	conteudo := etapa.SQLUp
	if reverter {
		conteudo = etapa.SQLDown
	}
	// Proteção conservadora contra referências diretas acidentais, inclusive em comentários.
	referencia, _ := regexp.Match("(?i)(^|[^a-z0-9_$])"+regexp.QuoteMeta(sessao.nome)+"([^a-z0-9_$]|$)", conteudo)
	if referencia || bytes.Contains(bytes.ToLower(conteudo), []byte(nomeAuditoria(sessao.nome))) {
		return fmt.Errorf("o script faz referência à tabela interna %s", sessao.tabela)
	}
	if !sessao.transacao {
		if erro := sessao.iniciar(ctx, sessao.conexao, etapa, reverter); erro != nil {
			return erro
		}
		if erro := sessao.aplicar(ctx, sessao.conexao, conteudo, etapa, reverter); erro != nil {
			if !sessao.conexao.IsClosed() && sessao.conexao.PgConn().TxStatus() == 'I' {
				limpeza, cancelar := context.WithTimeout(context.Background(), sessao.tempoLimite)
				defer cancelar()
				// O diagnóstico de aplicar é sanitizado pelo adaptador. Nunca persistir SQL ou erros brutos.
				_, falhou := sessao.conexao.Exec(limpeza, "UPDATE "+sessao.tabela+" SET error_message=$2 WHERE version=$1 AND execution_status='dirty'", etapa.Versao, erro.Error())
				if falhou != nil {
					erro = errors.Join(erro, falha(limpeza, "salvar diagnóstico", falhou))
				}
			}
			return fmt.Errorf("execução sem transação: verifique possíveis alterações parciais e o estado dirty antes de usar repair: %w", erro)
		}
		return nil
	}
	transacao, erro := sessao.conexao.Begin(ctx)
	if erro != nil {
		return falha(ctx, "iniciar transação", erro)
	}
	defer func() {
		limpeza, cancelar := context.WithTimeout(context.Background(), sessao.tempoLimite)
		defer cancelar()
		if erro := transacao.Rollback(limpeza); erro != nil && !errors.Is(erro, pgx.ErrTxClosed) {
			resultado = errors.Join(resultado, falha(limpeza, "desfazer transação", erro))
		}
	}()
	if erro := sessao.iniciar(ctx, transacao, etapa, reverter); erro != nil {
		return erro
	}
	if erro := sessao.aplicar(ctx, transacao, conteudo, etapa, reverter); erro != nil {
		return erro
	}
	if erro := transacao.Commit(ctx); erro != nil {
		return falha(ctx, "confirmar transação (consulte o histórico antes de repetir)", erro)
	}
	return nil
}

func (sessao *Sessao) aplicar(ctx context.Context, banco executor, conteudo []byte, etapa migration.Etapa, reverter bool) error {
	inicio := time.Now()
	// Sem argumentos, pgx envia todo o script pelo protocolo simples.
	if _, erro := banco.Exec(ctx, string(conteudo)); erro != nil {
		return falha(ctx, "executar SQL", erro)
	}
	esperado := byte('I')
	if sessao.transacao {
		esperado = 'T'
	}
	if sessao.conexao.PgConn().TxStatus() != esperado {
		return fmt.Errorf("o script alterou o estado da transação; verifique o banco antes de repetir")
	}
	return sessao.registrar(ctx, banco, etapa, reverter, time.Since(inicio).Milliseconds())
}
