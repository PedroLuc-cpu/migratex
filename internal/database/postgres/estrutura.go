package postgres

import (
	"context"
	"crypto/sha256"
	"fmt"
)

func nomeAuditoria(nome string) string {
	return fmt.Sprintf("migratex_audit_%x", sha256.Sum256([]byte(nome)))[:47]
}

func (sessao *Sessao) inicializar(ctx context.Context, leitura bool) error {
	consulta, cancelar := context.WithTimeout(ctx, sessao.tempoLimite)
	defer cancelar()
	var existe bool
	if erro := sessao.conexao.QueryRow(consulta, "SELECT pg_catalog.to_regclass($1) IS NOT NULL", sessao.tabela).Scan(&existe); erro != nil {
		return falha(consulta, "verificar tabela de histórico", erro)
	}
	if !existe {
		if leitura {
			return fmt.Errorf("tabela de histórico ausente; validate não cria tabelas")
		}
		_, erro := sessao.conexao.Exec(consulta, `CREATE TABLE `+sessao.tabela+` (
version VARCHAR(14) PRIMARY KEY,
name VARCHAR(255) NOT NULL,
checksum VARCHAR(64) NOT NULL,
checksum_down VARCHAR(64) NOT NULL,
applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
execution_time_ms BIGINT NOT NULL,
success BOOLEAN NOT NULL DEFAULT TRUE,
execution_type TEXT NOT NULL DEFAULT 'migration',
execution_status TEXT NOT NULL DEFAULT 'applied',
direction TEXT NOT NULL DEFAULT '',
started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
error_message TEXT NOT NULL DEFAULT ''
)`)
		if erro != nil {
			return falha(consulta, "criar tabela de histórico", erro)
		}
		return nil
	}
	if erro := sessao.conferirEstrutura(consulta); erro != nil {
		return erro
	}
	if !sessao.legado || leitura {
		return nil
	}
	// Uma única mensagem do protocolo simples mantém a evolução em uma transação implícita.
	_, erro := sessao.conexao.Exec(consulta, `ALTER TABLE `+sessao.tabela+`
ADD COLUMN execution_type TEXT NOT NULL DEFAULT 'migration',
ADD COLUMN execution_status TEXT NOT NULL DEFAULT 'applied',
ADD COLUMN direction TEXT NOT NULL DEFAULT '',
ADD COLUMN started_at TIMESTAMPTZ,
ADD COLUMN error_message TEXT NOT NULL DEFAULT '';
UPDATE `+sessao.tabela+` SET started_at=applied_at;
ALTER TABLE `+sessao.tabela+` ALTER COLUMN started_at SET NOT NULL, ALTER COLUMN started_at SET DEFAULT NOW()`)
	if erro != nil {
		return falha(consulta, "evoluir histórico da Etapa 2", erro)
	}
	sessao.legado = false
	return nil
}

func (sessao *Sessao) conferirEstrutura(ctx context.Context) error {
	linhas, erro := sessao.conexao.Query(ctx, `SELECT a.attname,pg_catalog.format_type(a.atttypid,a.atttypmod),a.attnotnull,
EXISTS(SELECT 1 FROM pg_catalog.pg_index i WHERE i.indrelid=a.attrelid AND i.indisprimary AND i.indnkeyatts=1 AND i.indkey[0]=a.attnum)
FROM pg_catalog.pg_attribute a JOIN pg_catalog.pg_class c ON c.oid=a.attrelid
WHERE a.attrelid=pg_catalog.to_regclass($1) AND c.relkind='r' AND a.attnum>0 AND NOT a.attisdropped`, sessao.tabela)
	if erro != nil {
		return falha(ctx, "inspecionar histórico", erro)
	}
	defer linhas.Close()
	const instante = "timestamp with time zone"
	base := map[string]string{"version": "character varying(14)", "name": "character varying(255)", "checksum": "character varying(64)", "checksum_down": "character varying(64)", "applied_at": instante, "execution_time_ms": "bigint", "success": "boolean"}
	novas := map[string]string{"execution_type": "text", "execution_status": "text", "direction": "text", "started_at": instante, "error_message": "text"}
	total := len(novas)
	for linhas.Next() {
		var coluna, tipo string
		var obrigatoria, primaria bool
		if erro := linhas.Scan(&coluna, &tipo, &obrigatoria, &primaria); erro != nil {
			return falha(ctx, "ler estrutura do histórico", erro)
		}
		esperado := base[coluna]
		if esperado == "" {
			esperado = novas[coluna]
		}
		if esperado == "" {
			continue
		}
		if !obrigatoria || tipo != esperado || primaria != (coluna == "version") {
			return fmt.Errorf("histórico incompatível na coluna %s", coluna)
		}
		delete(base, coluna)
		delete(novas, coluna)
	}
	if erro := linhas.Err(); erro != nil {
		return falha(ctx, "inspecionar histórico", erro)
	}
	if len(base) > 0 || len(novas) != 0 && len(novas) != total {
		return fmt.Errorf("estrutura de histórico incompleta ou incompatível com a Etapa 2")
	}
	sessao.legado = len(novas) == total
	return nil
}
