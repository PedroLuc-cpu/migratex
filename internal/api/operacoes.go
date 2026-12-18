package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"time"
)

type Pedido struct {
	Tipo, Origem, Destino, Versao, Plano, Estrategia, Confirmacao, Parada, EsquemaOrigem, EsquemaDestino string
	Tabelas                                                                                              []string
	Suspensas                                                                                            bool
	Passos                                                                                               int
}
type Operacao struct {
	ID, Tipo, Origem, Destino, Estado, Erro, Responsavel string
	Inicio                                               time.Time
	Fim                                                  *time.Time
	Eventos                                              []string
	Resultado                                            any
}

func (s *Servidor) salvar(op *Operacao) error {
	dados, erro := json.Marshal(op)
	if erro != nil {
		return erro
	}
	_, erro = s.db.Exec("INSERT INTO operacoes VALUES(?,?) ON CONFLICT(id) DO UPDATE SET registro=excluded.registro", op.ID, dados)
	if erro == nil && s.Notificar != nil {
		s.Notificar(*op)
	}
	return erro
}
func (s *Servidor) Operacoes() Resposta {
	linhas, erro := s.db.Query("SELECT json_remove(registro,'$.Resultado') FROM operacoes ORDER BY rowid DESC LIMIT 1000")
	if erro != nil {
		return recusar(500, "Operações indisponíveis")
	}
	defer linhas.Close()
	lista := []json.RawMessage{}
	for linhas.Next() {
		var b []byte
		if linhas.Scan(&b) != nil {
			return recusar(500, "Falha na leitura")
		}
		lista = append(lista, b)
	}
	return sucesso(lista)
}
func (s *Servidor) registro(id string) (Operacao, error) {
	var op Operacao
	var b []byte
	if erro := s.db.QueryRow("SELECT registro FROM operacoes WHERE id=?", id).Scan(&b); erro != nil {
		return op, erro
	}
	erro := json.Unmarshal(b, &op)
	return op, erro
}
func (s *Servidor) Detalhe(codigo string) Resposta {
	op, erro := s.registro(codigo)
	if erro != nil {
		return recusar(404, "Operação não encontrada")
	}
	return sucesso(op)
}
func (s *Servidor) eventos(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	relogio := time.NewTicker(time.Second)
	defer relogio.Stop()
	for {
		op, erro := s.registro(chi.URLParam(r, "id"))
		if erro != nil {
			return
		}
		op.Resultado = nil
		dados, _ := json.Marshal(op)
		if _, erro = fmt.Fprintf(w, "data: %s\n\n", dados); erro != nil {
			return
		}
		http.NewResponseController(w).Flush()
		if op.Fim != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		case <-relogio.C:
		}
	}
}
func (s *Servidor) Iniciar(p Pedido) Resposta {
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	a, _, erro := s.buscar(p.Origem)
	d, _, _ := s.buscar(p.Destino)
	par := false
	escrita := false
	switch p.Tipo {
	case "comparar", "planejar", "conferir", "revalidar", "backup":
		par = true
	case "transferir", "aplicar", "upgrade":
		par = true
		escrita = true
	case "up", "down", "baseline", "repair-applied", "repair-pending":
		escrita = true
	case "validar", "inspecionar":
	default:
		erro = errors.New("tipo inválido")
	}
	if erro != nil || p.Passos < 0 || par && (d.ID == "" || d.ID == a.ID || d.Papel == "Origem" || a.Papel == "Destino") || escrita && p.Confirmacao != map[bool]string{true: d.Nome, false: a.Nome}[par] {
		s.liberar()
		return recusar(400, "Confira os perfis, papéis e o nome digitado para confirmação")
	}
	op := Operacao{ID: rand.Text(), Tipo: p.Tipo, Origem: a.Nome, Destino: d.Nome, Estado: "Pending", Inicio: time.Now().UTC(), Responsavel: "Administrador", Eventos: []string{"Pending"}}
	cancelavel := p.Tipo == "transferir" || p.Tipo == "comparar" || p.Tipo == "planejar" || p.Tipo == "inspecionar"
	return s.agendar(op, escrita, cancelavel, func(ctx context.Context, op *Operacao, avisar func(string)) error {
		var erro error
		switch p.Tipo {
		case "comparar", "transferir", "aplicar":
			erro = s.dados(ctx, p, op, avisar)
		case "inspecionar", "planejar", "conferir", "upgrade", "revalidar", "backup":
			erro = s.upgrade(ctx, p, op, avisar)
		default:
			erro = s.executarMigracao(ctx, p, op, avisar)
		}

		return erro
	})
}

// agendar recebe uma reserva já adquirida e a libera depois de persistir o fim.
func (s *Servidor) agendar(op Operacao, escrita, cancelavel bool, executar func(context.Context, *Operacao, func(string)) error) Resposta {
	if s.salvar(&op) != nil {
		s.liberar()
		return recusar(500, "Falha ao registrar operação")
	}
	inicial := op
	s.grupo.Go(func() {
		defer s.liberar()
		ctx, cancelar := context.WithTimeout(s.ctx, 2*time.Hour)
		defer cancelar()
		if cancelavel {
			s.mu.Lock()
			s.emExecucao = op.ID
			s.interromper = cancelar
			s.mu.Unlock()
			defer func() { s.mu.Lock(); s.emExecucao = ""; s.interromper = nil; s.mu.Unlock() }()
		}
		avisar := func(texto string) {
			op.Eventos = append(op.Eventos, texto)
			if s.salvar(&op) != nil {
				cancelar()
			}
		}
		op.Estado = "Running"
		avisar("Running")

		erro := executar(ctx, &op, avisar)
		if erro != nil {
			op.Erro = erro.Error()
			if ctx.Err() != nil {
				op.Eventos = append(op.Eventos, "CancelRequested")
				escrita = escrita || op.Estado == "RecoveryRequired"
				op.Estado = "Cancelled"
				op.Erro = "Operação interrompida"
				if escrita {
					op.Estado = "RecoveryRequired"
					op.Erro = "Interrupção durante escrita. Confira o destino."
				}
			}
			if op.Estado == "Running" {
				op.Estado = "Failed"
				if escrita {
					op.Estado = "RecoveryRequired"
				}
			}
		} else if op.Estado == "Running" {
			op.Estado = "Completed"
		}
		agora := time.Now().UTC()
		op.Fim = &agora
		avisar(op.Estado)
	})
	return Resposta{Valor: inicial, Codigo: 202}
}
func (s *Servidor) recuperar() error {
	_, erro := s.db.Exec(`UPDATE operacoes SET registro=json_set(registro,'$.Estado','RecoveryRequired','$.Erro','Servidor interrompido. Confira o ambiente antes de repetir.','$.Fim',?) WHERE json_extract(registro,'$.Fim') IS NULL`, time.Now().UTC().Format(time.RFC3339))
	return erro
}

func (s *Servidor) Cancelar(codigo string) Resposta {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.interromper == nil || s.emExecucao != codigo {
		return recusar(409, "Cancelamento indisponível nesta etapa")
	}
	s.interromper()
	return sucesso("CancelRequested")
}
