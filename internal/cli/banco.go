package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/pedroluc-cpu/migratex/internal/config"
	"github.com/pedroluc-cpu/migratex/internal/database/postgres"
	"github.com/pedroluc-cpu/migratex/internal/migration"
	"github.com/spf13/cobra"
)

func comandoBanco(nome, descricao string) *cobra.Command {
	var caminho string
	var limite int
	var forcar bool
	comando := &cobra.Command{Use: nome, Short: descricao, Args: semArgumentos, Example: "  migrate " + nome + " --config ./database/migratex.yaml"}
	opcoes := comando.Flags()
	opcoes.StringVar(&caminho, "config", config.NomeArquivo, "Arquivo de configuração YAML")
	switch nome {
	case "up", "down":
		padrao := 0
		if nome == "down" {
			padrao = 1
			opcoes.BoolVar(&forcar, "force", false, "Dispensar a confirmação da reversão múltipla")
		}
		opcoes.IntVar(&limite, "steps", padrao, "Número máximo de migrations")
		comando.Example += "\n  migrate " + nome + " --steps 2"
	case "history":
		opcoes.IntVar(&limite, "limit", 0, "Número máximo de registros")
	}
	comando.RunE = func(comando *cobra.Command, _ []string) error {
		for _, opcao := range []string{"steps", "limit"} {
			if opcoes.Changed(opcao) && limite <= 0 {
				return fmt.Errorf("--%s deve ser positivo", opcao)
			}
		}
		configuracao, erro := config.Carregar(caminho)
		if erro != nil {
			return erro
		}
		registro := novoRegistrador(comando.ErrOrStderr(), configuracao.Registro.Nivel, configuracao.Registro.Formato)
		registro.Debug("Iniciando operação no PostgreSQL", "comando", nome, "tabela", configuracao.Migracoes.Tabela)
		ctx := comando.Context()
		return postgres.ComSessao(ctx, configuracao, func(sessao *postgres.Sessao) error {
			motor := migration.Motor{Sessao: sessao, Diretorio: configuracao.Migracoes.Diretorio, TempoLimite: configuracao.Execucao.TempoLimite}
			switch nome {
			case "history":
				registros, erro := sessao.Historico(ctx, limite)
				if erro != nil {
					return erro
				}
				return exibirHistorico(comando.OutOrStdout(), registros)
			case "status":
				plano, erro := motor.Estado(ctx)
				if erro != nil {
					return erro
				}
				return exibirEstado(comando.OutOrStdout(), plano)
			default:
				return executarMigracoes(comando, motor, limite, forcar)
			}
		})
	}
	return comando
}

func executarMigracoes(comando *cobra.Command, motor migration.Motor, limite int, forcar bool) error {
	saida := comando.OutOrStdout()
	op := migration.Operacao{Reverter: comando.Name() == "down", Limite: limite}
	op.Confirmar = func(ctx context.Context, total int) error {
		if forcar {
			return nil
		}
		return confirmar(ctx, comando.InOrStdin(), comando.ErrOrStderr(), total)
	}
	acao := "Aplicadas"
	if op.Reverter {
		acao = "Revertidas"
	}
	op.Progresso = func(etapa migration.Etapa, indice, total int, tempo time.Duration) {
		fmt.Fprintf(saida, "[%d/%d] %s_%s OK (%s)\n", indice, total, etapa.Versao, etapa.Nome, tempo.Round(time.Microsecond))
	}
	inicio := time.Now()
	total, erro := motor.Executar(comando.Context(), op)
	if erro != nil {
		return erro
	}
	if total == 0 {
		if op.Reverter {
			fmt.Fprintln(saida, "Nenhuma migration aplicada para reverter.")
		} else {
			fmt.Fprintln(saida, "O banco já está atualizado.")
		}
		return nil
	}
	_, erro = fmt.Fprintf(saida, "%s: %d | Tempo total: %s\n", acao, total, time.Since(inicio).Round(time.Microsecond))
	return erro
}

func confirmar(ctx context.Context, entrada io.Reader, saida io.Writer, total int) error {
	fmt.Fprintf(saida, "Reverter %d migrations? Digite sim para confirmar: ", total)
	resposta := make(chan bool, 1)
	go func() {
		leitor := bufio.NewScanner(entrada)
		resposta <- leitor.Scan() && strings.EqualFold(strings.TrimSpace(leitor.Text()), "sim")
	}()
	select {
	case <-ctx.Done():
		return fmt.Errorf("confirmação cancelada ou tempo limite excedido")
	case aceito := <-resposta:
		if !aceito {
			return fmt.Errorf("reversão cancelada")
		}
		return nil
	}
}
