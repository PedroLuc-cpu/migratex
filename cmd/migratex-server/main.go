package main

import (
	"context"
	"errors"
	"github.com/pedroluc-cpu/migratex/internal/api"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ctx, cancelar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelar()
	porta, erro := net.Listen("tcp", "127.0.0.1:8790")
	if erro != nil {
		log.Fatal("Porta 8790 indisponível")
	}
	defer porta.Close()
	s, erro := api.Abrir(ctx, ".migratex-web", os.Getenv("MIGRATEX_ADMIN_TOKEN"), os.Getenv("MIGRATEX_READ_TOKEN"), os.Getenv("MIGRATEX_KEY"))
	if erro != nil {
		log.Fatal(erro)
	}
	defer s.Fechar()
	srv := &http.Server{Addr: "127.0.0.1:8790", Handler: s.Rotas("web/dist"), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, IdleTimeout: time.Minute}
	go func() {
		<-ctx.Done()
		prazo, fim := context.WithTimeout(context.Background(), 10*time.Second)
		defer fim()
		srv.Shutdown(prazo)
	}()
	log.Print("MigrateX Web em http://127.0.0.1:8790")
	if erro = srv.Serve(porta); erro != nil && !errors.Is(erro, http.ErrServerClosed) {
		log.Print("Não foi possível abrir o servidor")
		cancelar()
	}
}
