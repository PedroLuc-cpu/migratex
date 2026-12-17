package config

import (
	"fmt"
	"strings"
)

func (configuracao Configuracao) validar() error {
	if configuracao.Execucao.PermitirEstadoInconsistente || configuracao.Seguranca.PermitirDivergencia {
		return fmt.Errorf("execution.allow_dirty e safety.allow_checksum_mismatch devem ser false; inspecione o banco e restaure os arquivos antes de usar repair")
	}
	switch configuracao.BancoDeDados.Adaptador {
	case "postgres", "mysql", "sqlserver", "oracle":
	default:
		return fmt.Errorf("database.driver deve ser postgres, mysql, sqlserver ou oracle")
	}
	if strings.TrimSpace(configuracao.BancoDeDados.StringConexao) == "" {
		return fmt.Errorf("database.dsn é obrigatório")
	}
	if strings.TrimSpace(configuracao.Migracoes.Diretorio) == "" {
		return fmt.Errorf("migrations.directory é obrigatório")
	}
	if strings.TrimSpace(configuracao.Migracoes.Tabela) == "" {
		return fmt.Errorf("migrations.table é obrigatório")
	}
	if configuracao.Execucao.TempoLimite <= 0 {
		return fmt.Errorf("execution.timeout deve ser uma duração positiva, como 30s")
	}
	switch configuracao.Registro.Nivel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("logging.level deve ser debug, info, warn ou error")
	}
	if configuracao.Registro.Formato != "json" && configuracao.Registro.Formato != "text" {
		return fmt.Errorf("logging.format deve ser json ou text")
	}
	return nil
}
