// Package upgradeweb expõe os serviços de upgrade apenas em loopback.
package upgradeweb

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
)

//go:embed painel.html painel.css painel.js
var conteudo embed.FS

type pedido struct {
	Origem, Destino, Estrategia string
	Confirmacao                 u.Confirmacao
}
type tarefa struct {
	Finalizada     bool
	Resultado      any
	Erro, Operacao string
	criada         time.Time
}
type painel struct {
	servico u.Servico
	ctx     context.Context
	mu      sync.Mutex
	tarefas map[string]tarefa
	limite  chan struct{}
	grupo   sync.WaitGroup
}

func Servir(ctx context.Context, porta uint16, token string, s u.Servico, aliases []string) error {
	if porta == 0 || len(token) < 32 {
		return fmt.Errorf("informe uma porta válida e MIGRATEX_ADMIN_TOKEN com pelo menos 32 caracteres")
	}
	endereco := fmt.Sprintf("127.0.0.1:%d", porta)
	p := &painel{servico: s, ctx: ctx, tarefas: map[string]tarefa{}, limite: make(chan struct{}, 2)}
	srv := &http.Server{Addr: endereco, Handler: p.rotas(endereco, token, aliases), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second}
	fim := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			prazo, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancelar()
			srv.Shutdown(prazo)
		case <-fim:
		}
	}()
	erro := srv.ListenAndServe()
	close(fim)
	if erro == http.ErrServerClosed {
		p.grupo.Wait()
		return nil
	}
	return erro
}

func responder(w http.ResponseWriter, valor any, erro error) {
	if erro != nil {
		http.Error(w, erro.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	u.JSON(w, valor)
}

func (p *painel) rotas(endereco, token string, aliases []string) http.Handler {
	mux := http.NewServeMux()
	for _, arquivo := range []string{"painel.html", "painel.js", "painel.css"} {
		rota := "/" + arquivo
		if arquivo == "painel.html" {
			rota = "/{$}"
		}
		mux.HandleFunc("GET "+rota, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, conteudo, arquivo) })
	}
	const base = "/api/upgrades/"
	mux.HandleFunc("GET "+base+"profiles", func(w http.ResponseWriter, r *http.Request) { responder(w, aliases, nil) })
	mux.HandleFunc("GET "+base+"jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		t, ok := p.tarefas[r.PathValue("id")]
		p.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		responder(w, t, nil)
	})
	mux.HandleFunc("GET "+base+"plans/{id}", func(w http.ResponseWriter, r *http.Request) {
		plano, erro := p.servico.Plano(r.PathValue("id"))
		responder(w, plano, erro)
	})
	mux.HandleFunc("GET "+base+"operations/{id}", func(w http.ResponseWriter, r *http.Request) {
		op, erro := p.servico.Status(r.PathValue("id"))
		responder(w, op, erro)
	})
	mux.HandleFunc("GET "+base+"operations/{id}/report", func(w http.ResponseWriter, r *http.Request) {
		op, erro := p.servico.Status(r.PathValue("id"))
		if erro != nil {
			responder(w, nil, erro)
			return
		}
		if r.URL.Query().Get("format") == "markdown" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			u.Relatar(w, op, "markdown")
			return
		}
		responder(w, op, nil)
	})
	mux.HandleFunc("POST "+base+"operations/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		responder(w, "CancelRequested", p.servico.Cancelar(r.PathValue("id")))
	})
	for _, rota := range []string{"inspect", "analyze", "plans", "plans/{id}/check", "plans/{id}/execute", "operations/{id}/validate"} {
		mux.HandleFunc("POST "+base+rota, func(w http.ResponseWriter, r *http.Request) {
			var dados pedido
			leitor := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
			leitor.DisallowUnknownFields()
			if leitor.Decode(&dados) != nil || leitor.Decode(new(any)) != io.EOF {
				http.Error(w, "pedido inválido", 400)
				return
			}
			select {
			case p.limite <- struct{}{}:
			default:
				http.Error(w, "aguarde a tarefa atual", 429)
				return
			}
			chave := rand.Text()
			p.mu.Lock()
			for id, t := range p.tarefas {
				if t.Finalizada && time.Since(t.criada) > 15*time.Minute {
					delete(p.tarefas, id)
				}
			}
			p.tarefas[chave] = tarefa{criada: time.Now()}
			p.mu.Unlock()
			id := r.PathValue("id")
			p.grupo.Go(func() { p.trabalhar(chave, rota, id, dados) })
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			u.JSON(w, map[string]string{"ID": chave})
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != endereco || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+endereco {
			http.Error(w, "origem inválida", 403)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "acesso negado", 401)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (p *painel) trabalhar(chave, rota, id string, d pedido) {
	defer func() { <-p.limite }()
	s := p.servico
	ctx, cancelar := context.WithTimeout(p.ctx, s.TempoLimite)
	defer cancelar()
	var valor any
	var erro error
	switch rota {
	case "inspect":
		valor, erro = s.Banco.Inspecionar(ctx, d.Origem)
	case "analyze":
		valor, erro = s.Analisar(ctx, d.Origem, d.Destino, d.Estrategia)
	case "plans":
		valor, erro = s.Planejar(ctx, d.Origem, d.Destino, d.Estrategia)
	case "plans/{id}/check":
		valor, erro = s.Conferir(ctx, id)
	case "plans/{id}/execute":
		valor, erro = s.Executar(ctx, id, d.Confirmacao, func(texto string) {
			if !strings.HasPrefix(texto, "OP-") {
				return
			}
			p.mu.Lock()
			t := p.tarefas[chave]
			t.Operacao = texto
			p.tarefas[chave] = t
			p.mu.Unlock()
		})
	case "operations/{id}/validate":
		valor, erro = s.Revalidar(ctx, id)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.tarefas[chave]
	t.Finalizada = true
	t.Resultado = valor
	if erro != nil {
		t.Erro = erro.Error()
	}
	p.tarefas[chave] = t
}
