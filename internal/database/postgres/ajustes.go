package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pedroluc-cpu/migratex/internal/migration"
)

// Ajustar grava o lote e a auditoria juntos, independentemente de execution.transaction.
func (sessao *Sessao) Ajustar(ctx context.Context, ajustes []migration.Ajuste) (resultado error) {
	transacao, erro := sessao.conexao.Begin(ctx)
	if erro != nil {
		return falha(ctx, "iniciar ajuste", erro)
	}
	defer func() {
		limpeza, cancelar := context.WithTimeout(context.Background(), sessao.tempoLimite)
		defer cancelar()
		if erro := transacao.Rollback(limpeza); erro != nil && !errors.Is(erro, pgx.ErrTxClosed) {
			resultado = errors.Join(resultado, falha(limpeza, "desfazer ajuste", erro))
		}
	}()
	_, erro = transacao.Exec(ctx, "CREATE TABLE IF NOT EXISTS "+sessao.auditoria+` (
changed_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
changed_by TEXT NOT NULL DEFAULT current_user,
version VARCHAR(14) NOT NULL,name TEXT NOT NULL,operation TEXT NOT NULL,
previous_status TEXT NOT NULL,new_status TEXT NOT NULL,
checksum VARCHAR(64) NOT NULL,checksum_down VARCHAR(64) NOT NULL)`)
	if erro != nil {
		return falha(ctx, "inicializar auditoria", erro)
	}
	for _, ajuste := range ajustes {
		if erro := sessao.ajustarRegistro(ctx, transacao, ajuste); erro != nil {
			return fmt.Errorf("%s: %w", ajuste.Etapa.Versao, erro)
		}
	}
	if erro := transacao.Commit(ctx); erro != nil {
		return falha(ctx, "confirmar ajuste; confira o histórico antes de repetir", erro)
	}
	return nil
}

func (sessao *Sessao) ajustarRegistro(ctx context.Context, banco executor, ajuste migration.Ajuste) error {
	etapa := ajuste.Etapa
	var resultado pgconn.CommandTag
	var erro error
	switch {
	case ajuste.Destino == migration.Pendente:
		resultado, erro = banco.Exec(ctx, "DELETE FROM "+sessao.tabela+" WHERE version=$1 AND execution_status=$2 AND checksum=$3 AND checksum_down=$4", etapa.Versao, ajuste.Anterior, etapa.Checksum, etapa.ChecksumDown)
	case ajuste.Anterior == migration.Pendente:
		resultado, erro = banco.Exec(ctx, "INSERT INTO "+sessao.tabela+" (version,name,checksum,checksum_down,execution_time_ms,execution_type) VALUES ($1,$2,$3,$4,0,$5)", etapa.Versao, etapa.Nome, etapa.Checksum, etapa.ChecksumDown, ajuste.Origem)
	default:
		resultado, erro = banco.Exec(ctx, "UPDATE "+sessao.tabela+` SET execution_status='applied',success=true,execution_type='repair',direction='',error_message='' WHERE version=$1 AND execution_status='dirty' AND checksum=$2 AND checksum_down=$3`, etapa.Versao, etapa.Checksum, etapa.ChecksumDown)
	}
	if erro := conferirAlteracao(ctx, resultado, erro); erro != nil {
		return erro
	}
	resultado, erro = banco.Exec(ctx, "INSERT INTO "+sessao.auditoria+" (version,name,operation,previous_status,new_status,checksum,checksum_down) VALUES ($1,$2,$3,$4,$5,$6,$7)", etapa.Versao, etapa.Nome, ajuste.Origem, ajuste.Anterior, ajuste.Destino, etapa.Checksum, etapa.ChecksumDown)
	return conferirAlteracao(ctx, resultado, erro)
}
