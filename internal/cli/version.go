package cli

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
)

const Versao = "0.1.0"

func comandoVersao() *cobra.Command {
	return &cobra.Command{
		Use:     "version",
		Short:   "Display version information",
		Example: "  migrate version",
		Args:    semArgumentos,
		RunE: func(comando *cobra.Command, argumentos []string) error {
			_, erro := fmt.Fprintf(comando.OutOrStdout(), "MigrateX %s (%s)\n", Versao, runtime.Version())
			return erro
		},
	}
}
