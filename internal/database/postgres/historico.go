package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pedroluc-cpu/migratex/internal/migration"
)

func (sessao *Sessao) inicializar(ctx context.Context) error {
	consulta, cancelar := context.WithTimeout(ctx, sessao.tempoLimite)
	defer cancelar()
	_, erro := sessao.conexao.Exec(consulta, `CREATE TABLE IF NOT EXISTS `+sessao.tabela+` (
version VARCHAR(14) PRIMARY KEY,
name VARCHAR(255) NOT NULL,
checksum VARCHAR(64) NOT NULL,
checksum_down VARCHAR(64) NOT NULL,
applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
execution_time_ms BIGINT NOT NULL,
success BOOLEAN NOT NULL DEFAULT TRUE
)`)
	if erro != nil {
		return falha(consulta, "inicializar tabela de histórico", erro)
	}
	return nil
}

func (sessao *Sessao) Historico(ctx context.Context, limite int) ([]migration.Registro, error) {
	consulta, cancelar := context.WithTimeout(ctx, sessao.tempoLimite)
	defer cancelar()
	linhas, erro := sessao.conexao.Query(consulta, `SELECT version,name,checksum,checksum_down,applied_at,execution_time_ms,success FROM `+sessao.tabela+` ORDER BY applied_at DESC, version DESC LIMIT NULLIF($1::bigint,0)`, limite)
	if erro != nil {
		return nil, falha(consulta, "consultar histórico", erro)
	}
	defer linhas.Close()
	var registros []migration.Registro
	for linhas.Next() {
		var registro migration.Registro
		if erro := linhas.Scan(&registro.Versao, &registro.Nome, &registro.Checksum, &registro.ChecksumDown, &registro.AplicadaEm, &registro.TempoMS, &registro.Sucesso); erro != nil {
			return nil, falha(consulta, "ler registro do histórico", erro)
		}
		registros = append(registros, registro)
	}
	if erro := linhas.Err(); erro != nil {
		return nil, falha(consulta, "ler histórico", erro)
	}
	return registros, nil
}

type executor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func (sessao *Sessao) registrar(ctx context.Context, banco executor, etapa migration.Etapa, reverter bool, tempoMS int64) error {
	var resultado pgconn.CommandTag
	var erro error
	if reverter {
		resultado, erro = banco.Exec(ctx, "DELETE FROM "+sessao.tabela+" WHERE version=$1 AND checksum=$2 AND checksum_down=$3", etapa.Versao, etapa.Checksum, etapa.ChecksumDown)
	} else {
		resultado, erro = banco.Exec(ctx, "INSERT INTO "+sessao.tabela+" (version,name,checksum,checksum_down,execution_time_ms) VALUES ($1,$2,$3,$4,$5)", etapa.Versao, etapa.Nome, etapa.Checksum, etapa.ChecksumDown, tempoMS)
	}
	if erro != nil {
		return falha(ctx, "atualizar histórico", erro)
	}
	if resultado.RowsAffected() != 1 {
		return fmt.Errorf("atualização do histórico não afetou exatamente um registro")
	}
	return nil
}
