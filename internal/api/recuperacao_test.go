package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRecuperacao(t *testing.T) {
	pasta := t.TempDir()
	abrir := func() *Servidor {
		s, erro := Abrir(t.Context(), pasta, admin, leitura, strings.Repeat("bc", 32))
		if erro != nil {
			t.Fatal(erro)
		}
		return s
	}
	s := abrir()
	op := Operacao{ID: "incompleta", Inicio: time.Now(), Estado: "Running"}
	if erro := s.salvar(&op); erro != nil {
		t.Fatal(erro)
	}
	s.Fechar()
	s = abrir()
	defer s.Fechar()
	op, erro := s.registro(op.ID)
	if erro != nil || op.Estado != "RecoveryRequired" || op.Fim == nil {
		t.Fatal(op, erro)
	}
	if _, erro := s.registro("outra"); erro == nil {
		t.Fatal("operação inexistente")
	}
	ctx, cancelar := context.WithCancel(t.Context())
	defer cancelar()
	s.emExecucao = "teste"
	s.interromper = cancelar
	h := s.Rotas(t.TempDir())
	requisicao(t, h, "POST", "operations/teste/cancel", leitura, nil, 403)
	requisicao(t, h, "POST", "operations/errada/cancel", admin, nil, 409)
	requisicao(t, h, "POST", "operations/teste/cancel", admin, nil, 200)
	if ctx.Err() == nil {
		t.Fatal("cancelamento não executado")
	}
	for i := 0; i < 21; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:8790/api/connections", nil))
		if i == 20 && w.Code != 429 {
			t.Fatal("sem limitação")
		}
	}
}
