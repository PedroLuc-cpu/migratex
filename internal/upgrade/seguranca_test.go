package upgrade

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type ensaio struct {
	Adaptador
	plano   Plano
	impacto bool
}

func (a *ensaio) Analisar(context.Context, string, string, string, string) (Plano, error) {
	return a.plano, nil
}
func (a *ensaio) Estrategia(string) (Estrategia, error) { return a, nil }
func (a *ensaio) Executar(ctx context.Context, e *Execucao) error {
	return e.Etapa(ctx, "teste", a.impacto, func() error { return errors.New("falha controlada") })
}
func TestProtecoes(t *testing.T) {
	for _, r := range []Resultado{Manual, NaoVerificado, Incompativel, "desconhecido"} {
		if !(Plano{Verificacoes: []Verificacao{{Resultado: r}}}).Bloqueado() {
			t.Fatal(r)
		}
	}
	for _, modo := range []string{"antes", "depois", "cancelar", "concorrente"} {
		t.Run(modo, func(t *testing.T) {
			a := &ensaio{plano: Plano{Estrategia: "physical", Origem: Banco{Alias: "a", Cluster: "1"}, Destino: Banco{Alias: "b", Cluster: "2"}, Verificacoes: []Verificacao{{Resultado: Aviso}}}, impacto: modo == "depois"}
			s := Servico{a, t.TempDir(), time.Minute}
			ctx, cancelar := context.WithCancel(t.Context())
			defer cancelar()
			p, erro := s.Planejar(ctx, "a", "b", "physical")
			if erro != nil {
				t.Fatal(erro)
			}
			a.plano.Destino.Numero++
			if _, erro = s.Conferir(ctx, p.ID); erro == nil {
				t.Fatal("mudança ignorada")
			}
			a.plano.Destino.Numero--
			aceite := Confirmacao{Plano: p.ID, EscritasSuspensas: true}
			if _, erro = s.Executar(ctx, p.ID, aceite, nil); erro == nil {
				t.Fatal("faltou confirmar parada")
			}
			aceite.Parada = p.ID
			estado := Falhou
			switch modo {
			case "depois":
				estado = Recuperacao
			case "cancelar":
				cancelar()
				estado = Cancelada
			case "concorrente":
				if erro = s.reservar("cluster-31.lock", "ocupado"); erro != nil {
					t.Fatal(erro)
				}
			}
			op, erro := s.Executar(ctx, p.ID, aceite, nil)
			if erro == nil || op.Estado != estado {
				t.Fatalf("%+v %v", op, erro)
			}
			salva, erro := s.Status(op.ID)
			if erro != nil || salva.Estado != estado {
				t.Fatal(erro)
			}
			if modo == "concorrente" && len(op.Eventos) > 0 {
				t.Fatal("lock ignorado")
			}
			if _, erro = s.Executar(ctx, p.ID, aceite, nil); erro == nil {
				t.Fatal("plano reutilizado")
			}
			for _, formato := range []string{"json", "markdown"} {
				var b bytes.Buffer
				if erro = Relatar(&b, op, formato); erro != nil || !strings.Contains(b.String(), op.ID) {
					t.Fatal(erro)
				}
			}
		})
	}
}
