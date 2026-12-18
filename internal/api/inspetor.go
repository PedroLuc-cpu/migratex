package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/pedroluc-cpu/migratex/internal/studio"
	"time"
)

func (s *Servidor) prepararAmbientes() bool {
	_, e := s.db.Exec(`CREATE TABLE IF NOT EXISTS ambientes_studio(
 id TEXT PRIMARY KEY, workspace TEXT NOT NULL,container TEXT NOT NULL DEFAULT '',
 estado TEXT NOT NULL,versao TEXT, criado TEXT DEFAULT CURRENT_TIMESTAMP,verificado TEXT,
 retencao TEXT DEFAULT 'manual',sincronizado TEXT)`)
	return e == nil
}
func (s *Servidor) Inspecionar(pai context.Context, id string, p studio.Pedido) Resposta {
	if s.PastaDesktop == "" || id == "" || p.Tempo < 0 || p.Tempo > 60 {
		return recusar(400, "Pedido inválido")
	}
	// O evento de conclusão pode chegar à janela antes do defer do worker.
	if p.Acao == "estado" {
		// Ao reabrir o Studio, as sondagens de origem e destino dividem o mesmo worker.
		espera := 2 * time.Second
		if p.Tempo == 60 {
			espera = 20 * time.Second
		}
		select {
		case s.ocupado <- struct{}{}:
		case <-pai.Done():
			return recusar(499, "Verificação cancelada")
		case <-time.After(espera):
			return recusar(409, "Aguarde a operação em andamento")
		}
	} else if !s.reservar() {
		return recusar(409, "Aguarde a operação em andamento")
	}
	defer s.liberar()
	if !s.prepararAmbientes() {
		return recusar(500, "Registro de ambientes indisponível")
	}
	r := studio.Referencia{ID: id}
	var estado string
	if s.db.QueryRow("SELECT estado,container FROM ambientes_studio WHERE id=?", id).Scan(&estado, &r.Container) != nil {
		return recusar(404, "Sem ambiente retido. Restaure o backup em isolamento novamente.")
	}
	salvar := func(v string) bool {
		return s.alterar("Ambiente: "+v, id, "UPDATE ambientes_studio SET estado=?,verificado=CURRENT_TIMESTAMP WHERE id=?", v, id)
	}
	if p.Tempo == 0 {
		p.Tempo = 20
	}
	ctx, cancelar := context.WithTimeout(pai, time.Duration(p.Tempo)*time.Second)
	defer cancelar()
	if estado == "Removed" {
		if p.Acao == "estado" {
			return sucesso(estado)
		}
		return recusar(410, "Ambiente removido")
	}
	switch p.Acao {
	case "estado", "iniciar", "parar", "remover":
		if p.Acao == "remover" {
			if p.Confirmacao != id {
				return recusar(400, "Confirme o identificador do ambiente")
			}
			if !salvar("Removing") {
				return recusar(500, "Falha ao registrar remoção")
			}
		}
		novo, e := r.Controlar(ctx, p.Acao)
		if !salvar(novo) {
			return recusar(500, "Falha ao salvar estado")
		}
		if e != nil && p.Acao != "estado" {
			return recusar(503, "Confira o Docker e a disponibilidade do ambiente")
		}
		return sucesso(novo)
	case "resumo", "objetos", "dados", "campo", "detalhes", "inventario":
	default:
		return recusar(400, "Consulta não permitida")
	}
	if estado != "Available" {
		return recusar(409, "Verifique o ambiente antes de consultar")
	}
	s.mu.Lock()
	s.emExecucao = "inspetor:" + id
	s.interromper = cancelar
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.emExecucao = ""; s.interromper = nil; s.mu.Unlock() }()
	if !salvar("Inspecting") {
		return recusar(500, "Não foi possível registrar a leitura")
	}
	v, e := r.Consultar(ctx, p)
	if e != nil {
		if ctx.Err() != nil {
			salvar("Available")
			if errors.Is(ctx.Err(), context.Canceled) {
				return recusar(499, "Leitura cancelada")
			}
			return recusar(408, "Tempo limite da leitura atingido")
		}
		novo, _ := r.Controlar(ctx, "estado")
		salvar(novo)
		if novo != "Available" {
			return recusar(503, "Ambiente indisponível. Verifique o Docker e reconecte.")
		}
		return recusar(422, "Falha na leitura. Confira objeto, tipo, filtros, limites e ordenação.")
	}
	if !salvar("Available") {
		return recusar(500, "Falha ao concluir leitura")
	}
	if inv, ok := v.(studio.Inventario); ok {
		op, erro := s.registro(id)
		if erro != nil || op.Tipo != "restaurar-backup" || op.Estado != "Completed" {
			return recusar(409, "Restauração indisponível")
		}
		inv.Workspace = op.Origem
		b, erro := json.Marshal(inv)
		if erro != nil || !s.alterar("Atualizar inventário", id, "UPDATE operacoes SET registro=json_set(registro,'$.Resultado',json(?)) WHERE id=?", string(b), id) {
			return recusar(500, "Erro ao atualizar inventário")
		}
		if _, erro = s.db.Exec("UPDATE ambientes_studio SET sincronizado=CURRENT_TIMESTAMP WHERE id=?", id); erro != nil {
			return recusar(500, "Erro ao registrar sincronização")
		}
		return sucesso(inv)
	}
	return sucesso(v)
}
