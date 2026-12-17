package cli

import (
	"context"
	"fmt"
	"github.com/pedroluc-cpu/migratex/internal/upgradeweb"
	"maps"
	"os"
	"slices"

	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
	"github.com/pedroluc-cpu/migratex/internal/upgrade/postgres"
	"github.com/spf13/cobra"
)

func comandoUpgrade() *cobra.Command {
	var arquivo string
	raiz := &cobra.Command{Use: "upgrade", Short: "Planejar e executar atualizações do PostgreSQL"}
	raiz.PersistentFlags().StringVar(&arquivo, "config", "upgrade.yaml", "Perfis de atualização")
	var porta uint16
	painel := &cobra.Command{Use: "serve", Args: semArgumentos, Short: "Abrir API e painel autenticados em loopback", RunE: func(cmd *cobra.Command, _ []string) error {
		s, erro := postgres.Abrir(arquivo)
		if erro != nil {
			return erro
		}
		adaptador := s.Banco.(postgres.Adaptador)
		fmt.Fprintf(cmd.ErrOrStderr(), "Painel local em http://127.0.0.1:%d/\n", porta)
		return upgradeweb.Servir(cmd.Context(), porta, os.Getenv("MIGRATEX_ADMIN_TOKEN"), s, slices.Sorted(maps.Keys(adaptador.Servidores)))
	}}
	painel.Flags().Uint16Var(&porta, "port", 8787, "Porta HTTP local")
	raiz.AddCommand(painel)
	var planejar *cobra.Command
	for _, nome := range []string{"inspect", "analyze", "plan", "show", "check", "execute", "status", "cancel", "validate", "verify-backup", "report"} {
		var origem, destino, estrategia, formato string
		var aceite u.Confirmacao
		cmd := &cobra.Command{Use: nome, Args: semArgumentos}
		cmd.Short = map[string]string{"inspect": "Inspecionar a origem", "analyze": "Avaliar compatibilidade", "plan": "Persistir plano", "show": "Exibir plano", "check": "Revalidar pré-requisitos", "execute": "Executar plano confirmado", "cancel": "Solicitar cancelamento", "status": "Consultar operação", "validate": "Comparar o destino com a origem planejada", "verify-backup": "Reverificar o backup da operação", "report": "Exportar relatório"}[nome]
		flags := cmd.Flags()
		switch nome {
		case "inspect", "analyze", "plan":
			flags.StringVar(&origem, "source", "", "Alias de origem")
			if nome != "inspect" {
				flags.StringVar(&destino, "target", "", "Alias de destino")
				flags.StringVar(&estrategia, "strategy", "logical", "logical ou physical")
			}
		default:
			cmd.Use += " ID"
			cmd.Args = cobra.ExactArgs(1)
		}
		if nome == "report" {
			flags.StringVar(&formato, "format", "markdown", "markdown ou json")
		}
		if nome == "execute" {
			flags.StringVar(&aceite.Plano, "confirm", "", "ID do plano revisado")
			flags.BoolVar(&aceite.EscritasSuspensas, "writes-stopped", false, "Confirmar suspensão das escritas e backup externo")
			flags.StringVar(&aceite.Parada, "confirm-stop", "", "ID do plano para autorizar a parada física")
		}
		cmd.RunE = func(comando *cobra.Command, args []string) error {
			s, erro := postgres.Abrir(arquivo)
			if erro != nil {
				return erro
			}
			ctx, cancelar := context.WithTimeout(comando.Context(), s.TempoLimite)
			defer cancelar()
			out := comando.OutOrStdout()
			var id string
			if len(args) > 0 {
				id = args[0]
			}
			switch nome {
			case "verify-backup":
				backup, erro := s.VerificarBackup(ctx, id)
				if erro != nil {
					return erro
				}
				return u.JSON(out, backup)
			case "cancel":
				return s.Cancelar(id)
			case "inspect":
				b, erro := s.Banco.Inspecionar(ctx, origem)
				if erro != nil {
					return erro
				}
				return u.JSON(out, b)
			case "analyze", "plan", "show", "check":
				var p u.Plano
				switch nome {
				case "analyze":
					p, erro = s.Analisar(ctx, origem, destino, estrategia)
				case "plan":
					p, erro = s.Planejar(ctx, origem, destino, estrategia)
				case "show":
					p, erro = s.Plano(id)
				case "check":
					p, erro = s.Conferir(ctx, id)
				}
				if p.Estrategia != "" {
					if falha := u.JSON(out, p); falha != nil {
						return falha
					}
				}
				if erro == nil && nome == "analyze" && p.Bloqueado() {
					return fmt.Errorf("compatibilidade bloqueada")
				}
				return erro
			case "execute":
				p, erro := s.Plano(id)
				if erro != nil {
					return erro
				}
				fmt.Fprintln(comando.ErrOrStderr(), u.Resumo(p))
				op, erro := s.Executar(ctx, id, aceite, func(etapa string) { fmt.Fprintln(comando.ErrOrStderr(), etapa) })
				if op.ID != "" {
					fmt.Fprintln(out, op.ID, op.Estado)
				}
				return erro
			case "validate":
				lista, erro := s.Revalidar(ctx, id)
				if falha := u.JSON(out, lista); falha != nil {
					return falha
				}
				return erro
			default:
				op, erro := s.Status(id)
				if erro != nil {
					return erro
				}
				if nome == "status" {
					return u.JSON(out, op)
				}
				return u.Relatar(out, op, formato)
			}
		}
		if nome == "plan" {
			planejar = cmd
		}
		if nome == "show" {
			planejar.AddCommand(cmd)
		} else {
			raiz.AddCommand(cmd)
		}
	}
	return raiz
}
