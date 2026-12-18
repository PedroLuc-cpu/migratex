package api

import (
	"github.com/pedroluc-cpu/migratex/internal/studio"
	"testing"
	"time"
)

func TestAprovacaoPlano(t *testing.T) {
	agora := time.Unix(42, 0)
	p := studio.PlanoBackup{ID: "p", SHA256: "a", Livre: 256}
	q := p
	q.Livre = 333
	aprovado, e := aprovarPlano(p, q, agora)
	if e != nil || aprovado.Aprovado == nil || !aprovado.Aprovado.Equal(agora) {
		t.Fatal(e)
	}
	if _, e := aprovarPlano(aprovado, q, agora); e == nil {
		t.Fatal("duplicado")
	}
	q.SHA256 = "b"
	if _, e := aprovarPlano(p, q, agora); e == nil {
		t.Fatal("backup alterado")
	}
	q = p
	q.Bloqueios = []string{"sem espaço"}
	if _, e := aprovarPlano(p, q, agora); e == nil {
		t.Fatal("bloqueio ignorado")
	}
}
