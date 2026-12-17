package main

import (
	"fmt"
	"os"

	"github.com/pedroluc-cpu/migratex/internal/cli"
)

func main() {
	if erro := cli.NovoComandoRaiz().Execute(); erro != nil {
		fmt.Fprintln(os.Stderr, "Erro:", cli.MensagemErro(erro))
		os.Exit(1)
	}
}
