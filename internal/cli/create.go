package cli

import (
	"fmt"
	"time"

	"github.com/pedroluc-cpu/migratex/internal/config"
	"github.com/pedroluc-cpu/migratex/internal/migration"
	"github.com/spf13/cobra"
)

func comandoCriar() *cobra.Command {
	var caminho, diretorio string
	comando := &cobra.Command{
		Use:     "create NOME",
		Short:   "Create a new migration",
		Example: "  migrate create create_users_table\n  migrate create add_index --config database/migratex.yaml --path ./other",
		Args:    exigirNome,
		RunE: func(comando *cobra.Command, argumentos []string) error {
			configuracao, erro := config.CarregarLocal(caminho)
			if erro != nil {
				return erro
			}
			if diretorio == "" {
				diretorio = configuracao.Migracoes.Diretorio
			}
			registro := novoRegistrador(comando.ErrOrStderr(), configuracao.Registro.Nivel, configuracao.Registro.Formato)
			registro.Debug("Discovering migrations", "directory", diretorio)
			par, erro := migration.Criar(diretorio, argumentos[0], time.Now())
			if erro != nil {
				return erro
			}
			_, erro = fmt.Fprintf(comando.OutOrStdout(), "Created %s\nCreated %s\n", par.ArquivoUp, par.ArquivoDown)
			return erro
		},
	}
	comando.Flags().StringVar(&caminho, "config", config.NomeArquivo, "YAML configuration file")
	comando.Flags().StringVar(&diretorio, "path", "", "Override the migrations directory")
	return comando
}
