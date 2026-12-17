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
	raiz.AddCommand(comandoUpgrade(), comandoInicializar(), comandoCriar(), comandoVersao(),
		comandoBanco("baseline", "Registrar migrations existentes sem executar SQL"),
		comandoBanco("repair", "Corrigir o histórico após inspeção manual"),
		comandoBanco("validate", "Verificar a integridade sem modificar o banco"),
		comandoBanco("up", "Aplicar migrations pendentes"),
		comandoBanco("down", "Reverter migrations aplicadas"),
		comandoBanco("status", "Consultar o estado das migrations"),
		comandoBanco("history", "Consultar o histórico de execução"),
	)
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
