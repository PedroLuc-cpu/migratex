package config

import "time"

const NomeArquivo = "migratex.yaml"
const Modelo = `database:
  driver: postgres
  dsn: ${DATABASE_URL}

migrations:
  directory: ./migrations
  table: migratex_schema_migrations

execution:
  transaction: true
  timeout: 30s
  allow_dirty: false

logging:
  level: info
  format: text
`

type Configuracao struct {
	BancoDeDados struct {
		Adaptador     string `yaml:"driver"`
		StringConexao string `yaml:"dsn"`
	} `yaml:"database"`
	Migracoes struct {
		Diretorio string `yaml:"directory"`
		Tabela    string `yaml:"table"`
	} `yaml:"migrations"`
	Execucao struct {
		Transacao                   bool          `yaml:"transaction"`
		TempoLimite                 time.Duration `yaml:"timeout"`
		PermitirEstadoInconsistente bool          `yaml:"allow_dirty"`
	} `yaml:"execution"`
	Registro struct {
		Nivel   string `yaml:"level"`
		Formato string `yaml:"format"`
	} `yaml:"logging"`
}
