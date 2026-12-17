package api

import (
	"github.com/go-chi/chi/v5"
	"net/http"
)

type EntradaConexao struct {
	Perfil
	Senha string
}
type NovaMigracao struct{ Nome string }
type Resposta struct {
	Valor  any
	Erro   string
	Codigo int
}

func sucesso(v any) Resposta           { return Resposta{Valor: v, Codigo: 200} }
func recusar(c int, m string) Resposta { return Resposta{Codigo: c, Erro: m} }
func entregar(w http.ResponseWriter, resultado Resposta) {
	if resultado.Erro != "" {
		falhar(w, resultado.Codigo, resultado.Erro)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resultado.Codigo)
	responder(w, resultado.Valor)
}
func (s *Servidor) listar(w http.ResponseWriter, r *http.Request) { entregar(w, s.Conexoes()) }
func (s *Servidor) gravar(w http.ResponseWriter, r *http.Request) {
	var entrada EntradaConexao
	if !ler(w, r, &entrada) {
		return
	}
	entregar(w, s.GravarConexao(chi.URLParam(r, "id"), entrada))
}
func (s *Servidor) excluir(w http.ResponseWriter, r *http.Request) {
	entregar(w, s.ExcluirConexao(chi.URLParam(r, "id"), r.Header.Get("X-Confirmar")))
}
func (s *Servidor) testar(w http.ResponseWriter, r *http.Request) {
	entregar(w, s.TestarConexao(r.Context(), chi.URLParam(r, "id")))
}
func (s *Servidor) auditoria(w http.ResponseWriter, r *http.Request) { entregar(w, s.Auditoria()) }
func (s *Servidor) catalogo(w http.ResponseWriter, r *http.Request) {
	entregar(w, s.Catalogo(r.Context(), chi.URLParam(r, "id"), r.URL.Query().Get("schema")))
}
func (s *Servidor) criar(w http.ResponseWriter, r *http.Request) {
	var pedido NovaMigracao
	if !ler(w, r, &pedido) {
		return
	}
	entregar(w, s.CriarMigracao(pedido))
}
func (s *Servidor) migracoes(w http.ResponseWriter, r *http.Request) {
	entregar(w, s.Migracoes(r.Context(), r.URL.Query().Get("id"), r.Header.Get("Authorization") == "Bearer "+s.admin))
}
func (s *Servidor) listarOperacoes(w http.ResponseWriter, r *http.Request) {
	entregar(w, s.Operacoes())
}
func (s *Servidor) detalhe(w http.ResponseWriter, r *http.Request) {
	entregar(w, s.Detalhe(chi.URLParam(r, "id")))
}
func (s *Servidor) iniciar(w http.ResponseWriter, r *http.Request) {
	var p Pedido
	if !ler(w, r, &p) {
		return
	}
	entregar(w, s.Iniciar(p))
}
func (s *Servidor) cancelar(w http.ResponseWriter, r *http.Request) {
	entregar(w, s.Cancelar(chi.URLParam(r, "id")))
}
func (s *Servidor) resumo(w http.ResponseWriter, r *http.Request) { entregar(w, s.Resumo()) }
func (s *Servidor) atualizacoes(w http.ResponseWriter, r *http.Request) {
	entregar(w, s.Atualizacoes())
}
