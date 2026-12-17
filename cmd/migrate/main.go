package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/pedroluc-cpu/migratex/internal/cli"
)

func main() {
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt)
	erro := cli.NovoComandoRaiz().ExecuteContext(ctx)
	parar()
	if erro != nil {
		fmt.Fprintln(os.Stderr, "Erro:", cli.MensagemErro(erro))
		os.Exit(1)
	}
}
