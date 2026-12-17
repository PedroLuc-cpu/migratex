package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pedroluc-cpu/migratex/internal/migration"
)

func (sessao *Sessao) Historico(ctx context.Context, limite int) ([]migration.Registro, error) {
	consulta, cancelar := context.WithTimeout(ctx, sessao.tempoLimite)
	defer cancelar()
	ordem := "CASE WHEN execution_status='dirty' THEN started_at ELSE applied_at END"
	campos := "execution_status,execution_type,direction,started_at,error_message"
	if sessao.legado {
		ordem = "applied_at"
		campos = "'applied','migration','',applied_at,''"
	}
	linhas, erro := sessao.conexao.Query(consulta, `SELECT version,name,checksum,checksum_down,applied_at,execution_time_ms,success,`+campos+` FROM `+sessao.tabela+` ORDER BY `+ordem+` DESC, version DESC LIMIT NULLIF($1::bigint,0)`, limite)
	if erro != nil {
		return nil, falha(consulta, "consultar histórico", erro)
	}
	defer linhas.Close()
	var registros []migration.Registro
	for linhas.Next() {
		var registro migration.Registro
		if erro := linhas.Scan(&registro.Versao, &registro.Nome, &registro.Checksum, &registro.ChecksumDown, &registro.AplicadaEm, &registro.TempoMS, &registro.Sucesso, &registro.Estado, &registro.Origem, &registro.Direcao, &registro.Inicio, &registro.Motivo); erro != nil {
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

func (sessao *Sessao) iniciar(ctx context.Context, banco executor, etapa migration.Etapa, reverter bool) error {
	var resultado pgconn.CommandTag
	var erro error
	if reverter {
		resultado, erro = banco.Exec(ctx, "UPDATE "+sessao.tabela+` SET execution_status='dirty', success=false, direction='DOWN', started_at=clock_timestamp() WHERE version=$1 AND execution_status='applied' AND checksum=$2 AND checksum_down=$3`, etapa.Versao, etapa.Checksum, etapa.ChecksumDown)
	} else {
		resultado, erro = banco.Exec(ctx, "INSERT INTO "+sessao.tabela+` (version,name,checksum,checksum_down,execution_time_ms,success,execution_status,direction) VALUES ($1,$2,$3,$4,0,false,'dirty','UP')`, etapa.Versao, etapa.Nome, etapa.Checksum, etapa.ChecksumDown)
	}
	return conferirAlteracao(ctx, resultado, erro)
}

func (sessao *Sessao) registrar(ctx context.Context, banco executor, etapa migration.Etapa, reverter bool, tempoMS int64) error {
	var resultado pgconn.CommandTag
	var erro error
	if reverter {
		resultado, erro = banco.Exec(ctx, "DELETE FROM "+sessao.tabela+" WHERE version=$1 AND execution_status='dirty' AND direction='DOWN'", etapa.Versao)
	} else {
		resultado, erro = banco.Exec(ctx, "UPDATE "+sessao.tabela+` SET execution_status='applied', success=true,direction='',applied_at=clock_timestamp(),execution_time_ms=$2 WHERE version=$1 AND execution_status='dirty' AND direction='UP'`, etapa.Versao, tempoMS)
	}
	return conferirAlteracao(ctx, resultado, erro)
}

func conferirAlteracao(ctx context.Context, resultado pgconn.CommandTag, erro error) error {
	if erro != nil {
		return falha(ctx, "atualizar histórico", erro)
	}
	if resultado.RowsAffected() != 1 {
		return fmt.Errorf("atualização do histórico não afetou exatamente um registro")
	}
	return nil
}
