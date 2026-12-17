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
	var forcar, estrito, aplicada, revertida bool
	var versao string
	comando := &cobra.Command{Use: nome, Short: descricao, Args: semArgumentos, Example: "  migrate " + nome + " --config ./database/migratex.yaml"}
	opcoes := comando.Flags()
	opcoes.StringVar(&caminho, "config", config.NomeArquivo, "Arquivo de configuração YAML")
	if nome == "up" || nome == "down" || nome == "baseline" || nome == "repair" {
		opcoes.BoolVar(&forcar, "force", false, "Dispensar somente a confirmação interativa")
	}
	switch nome {
	case "validate":
		opcoes.BoolVar(&estrito, "strict", false, "Falhar também se houver migrations pendentes")
	case "baseline", "repair":
		opcoes.StringVar(&versao, "version", "", "Versão no formato YYYYMMDDHHMMSS")
		if nome == "repair" {
			opcoes.BoolVar(&aplicada, "mark-applied", false, "Confirmar que a migration foi aplicada manualmente")
			opcoes.BoolVar(&revertida, "mark-rolled-back", false, "Confirmar que a migration foi revertida manualmente")
		}
	case "up", "down":
		padrao := 0
		if nome == "down" {
			padrao = 1
		}
		opcoes.IntVar(&limite, "steps", padrao, "Número máximo de migrations")
		comando.Example += "\n  migrate " + nome + " --steps 2"
	case "history":
		opcoes.IntVar(&limite, "limit", 0, "Número máximo de registros")
	}
	comando.RunE = func(comando *cobra.Command, _ []string) error {
		if aplicada && revertida {
			return fmt.Errorf("escolha apenas --mark-applied ou --mark-rolled-back")
		}
		if opcoes.Changed("version") && versao == "" {
			return fmt.Errorf("--version não pode ser vazia")
		}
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
		abrir := postgres.ComSessao
		if nome == "validate" {
			abrir = postgres.ComLeitura
		}
		return abrir(ctx, configuracao, func(sessao *postgres.Sessao) error {
			motor := migration.Motor{Sessao: sessao, Diretorio: configuracao.Migracoes.Diretorio, TempoLimite: configuracao.Execucao.TempoLimite}
			motor.Seguranca = migration.Politica{
				ConfirmarSempre: configuracao.Seguranca.ExigirConfirmacao,
				Bloquear:        configuracao.Seguranca.BloquearDestrutivas,
				Avisar:          func(aviso string) { fmt.Fprintln(comando.ErrOrStderr(), "ATENÇÃO:", aviso) },
			}
			switch nome {
			case "validate":
				return validarHistorico(comando, motor, estrito)
			case "repair", "baseline":
				pedido := migration.Pedido{Versao: versao, Baseline: nome == "baseline"}
				if aplicada {
					pedido.Destino = migration.Aplicada
				}
				if revertida {
					pedido.Destino = migration.Pendente
				}
				return ajustarHistorico(comando, motor, pedido, forcar)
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
		if !op.Reverter {
			fmt.Fprintf(comando.ErrOrStderr(), "Aplicar %d migrations? ", total)
			return perguntar(ctx, comando.InOrStdin(), comando.ErrOrStderr())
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
	fmt.Fprintf(saida, "Reverter %d migrations? ", total)
	return perguntar(ctx, entrada, saida)
}

func perguntar(ctx context.Context, entrada io.Reader, saida io.Writer) error {
	fmt.Fprint(saida, "Digite sim para confirmar: ")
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
			return fmt.Errorf("operação cancelada")
		}
		return nil
	}
}

func validarHistorico(comando *cobra.Command, motor migration.Motor, estrito bool) error {
	resumo, erro := motor.Validar(comando.Context(), estrito)
	fmt.Fprintf(comando.OutOrStdout(), "Arquivos pareados: %d | Aplicadas: %d | Pendentes: %d | Dirty: %d | Checksums divergentes: %d\n", len(resumo.Plano), resumo.Aplicadas, resumo.Pendentes, resumo.Incompletas, resumo.Divergentes)
	if erro != nil {
		return fmt.Errorf("validação falhou: %w", erro)
	}
	fmt.Fprintln(comando.OutOrStdout(), "Histórico íntegro.")
	return nil

}

func ajustarHistorico(comando *cobra.Command, motor migration.Motor, pedido migration.Pedido, forcar bool) error {
	pedido.Confirmar = func(ctx context.Context, pergunta string) error {
		fmt.Fprintln(comando.ErrOrStderr(), pergunta)
		if forcar {
			return nil
		}
		return perguntar(ctx, comando.InOrStdin(), comando.ErrOrStderr())
	}
	total, erro := motor.Ajustar(comando.Context(), pedido)
	if erro != nil {
		return erro
	}
	if total == 0 {
		fmt.Fprintln(comando.OutOrStdout(), "Nenhuma alteração necessária.")
	} else {
		fmt.Fprintln(comando.OutOrStdout(), "Registros ajustados:", total)
	}
	return nil

}
