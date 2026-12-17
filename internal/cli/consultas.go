package cli

import (
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/pedroluc-cpu/migratex/internal/migration"
)

func exibirEstado(saida io.Writer, plano []migration.Etapa) error {
	atual := "nenhuma"
	aplicadas := 0
	for _, etapa := range plano {
		if etapa.Aplicada {
			aplicadas++
			atual = etapa.Versao
		}
	}
	tabela := tabwriter.NewWriter(saida, 0, 4, 2, ' ', 0)
	fmt.Fprintf(tabela, "PostgreSQL | Versão atual: %s\nVERSÃO\tNOME\tESTADO\n", atual)
	for _, etapa := range plano {
		estado := "PENDING"
		if etapa.Aplicada {
			estado = "APPLIED"
		}
		fmt.Fprintf(tabela, "%s\t%s\t%s\n", etapa.Versao, etapa.Nome, estado)
	}
	fmt.Fprintf(tabela, "Aplicadas: %d | Pendentes: %d\n", aplicadas, len(plano)-aplicadas)
	return tabela.Flush()
}

func exibirHistorico(saida io.Writer, registros []migration.Registro) error {
	tabela := tabwriter.NewWriter(saida, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tabela, "VERSÃO\tNOME\tDATA (UTC)\tTEMPO\tRESULTADO")
	for _, registro := range registros {
		resultado := "SUCESSO"
		if !registro.Sucesso {
			resultado = "FALHA"
		}
		fmt.Fprintf(tabela, "%s\t%s\t%s\t%d ms\t%s\n", registro.Versao, registro.Nome, registro.AplicadaEm.UTC().Format(time.RFC3339), registro.TempoMS, resultado)
	}
	return tabela.Flush()
}
