package cli

import (
	"io"
	"log/slog"
	"strings"

	"github.com/spf13/cobra"
)

func NovoComandoRaiz() *cobra.Command {
	raiz := &cobra.Command{
		Use:           "migrate",
		Short:         "MigrateX - Database Migration Tool",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	raiz.CompletionOptions.DisableDefaultCmd = true
	raiz.AddCommand(comandoInicializar(), comandoCriar(), comandoVersao())
	return raiz
}

func novoRegistrador(destino io.Writer, nivel, formato string) *slog.Logger {
	var severidade slog.Level
	if nivel != "" {
		if erro := severidade.UnmarshalText([]byte(strings.ToUpper(nivel))); erro != nil {
			severidade = slog.LevelInfo
		}
	}
	opcoes := &slog.HandlerOptions{Level: severidade}
	if formato == "json" {
		return slog.New(slog.NewJSONHandler(destino, opcoes))
	}
	return slog.New(slog.NewTextHandler(destino, opcoes))
}
