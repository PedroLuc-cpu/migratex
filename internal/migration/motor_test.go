package migration

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

type sessaoTeste struct {
	ajustes    []Ajuste
	registros  []Registro
	executadas []string
	falhar     string
}

func (sessao *sessaoTeste) Historico(context.Context, int) ([]Registro, error) {
	return sessao.registros, nil
}
func (sessao *sessaoTeste) Executar(_ context.Context, etapa Etapa, reverter bool) error {
	direcao := "up:"
	if reverter {
		direcao = "down:"
	}
	sessao.executadas = append(sessao.executadas, direcao+etapa.Nome)
	if sessao.falhar == etapa.Nome {
		return errors.New("falha de SQL")
	}
	return nil
}

func prepararMotor(teste *testing.T) (Motor, *sessaoTeste, []Etapa) {
	teste.Helper()
	sessao := &sessaoTeste{}
	motor := Motor{Sessao: sessao, Diretorio: teste.TempDir(), TempoLimite: time.Second}
	for indice, nome := range []string{"terceira", "segunda", "primeira"} {
		if _, erro := Criar(motor.Diretorio, nome, time.Date(2026, 12, 17, 10, 0, 3-indice, 0, time.UTC)); erro != nil {
			teste.Fatal(erro)
		}
	}
	plano, erro := motor.Estado(teste.Context())
	if erro != nil || len(plano) != 3 {
		teste.Fatal(plano, erro)
	}
	return motor, sessao, plano
}

func registroTeste(etapa Etapa) Registro {
	return Registro{Inicio: time.Unix(1, 0), AplicadaEm: time.Unix(1, 0), Estado: Aplicada, Origem: "migration", Versao: etapa.Versao, Nome: etapa.Nome, Sucesso: true, Checksum: etapa.Checksum, ChecksumDown: etapa.ChecksumDown}
}

func TestSelecaoEOrdem(teste *testing.T) {
	motor, sessao, plano := prepararMotor(teste)
	ctx := teste.Context()
	sessao.registros = []Registro{registroTeste(plano[0])}
	estado, erro := motor.Estado(ctx)
	if erro != nil || !estado[0].Aplicada || estado[1].Aplicada {
		teste.Fatal(estado, erro)
	}
	verificar := func(op Operacao, esperado ...string) {
		teste.Helper()
		sessao.executadas = nil
		total, erro := motor.Executar(ctx, op)
		if erro != nil || total != len(esperado) || !slices.Equal(sessao.executadas, esperado) {
			teste.Fatal(total, sessao.executadas, erro)
		}
	}
	verificar(Operacao{Limite: 1}, "up:segunda")
	verificar(Operacao{}, "up:segunda", "up:terceira")
	sessao.registros = append(sessao.registros, registroTeste(plano[1]))
	verificar(Operacao{Reverter: true}, "down:segunda")
	sessao.executadas = nil
	if _, erro := motor.Executar(ctx, Operacao{Reverter: true, Limite: 3}); erro == nil || len(sessao.executadas) != 0 {
		teste.Fatal("reversão múltipla sem confirmação")
	}
	verificar(Operacao{Reverter: true, Limite: 3, Confirmar: func(_ context.Context, total int) error {
		if total != 2 {
			teste.Fatal(total)
		}
		return nil
	}}, "down:segunda", "down:primeira")
}

func TestMotorInterrompeNaFalha(teste *testing.T) {
	motor, sessao, plano := prepararMotor(teste)
	sessao.falhar = "segunda"
	total, erro := motor.Executar(teste.Context(), Operacao{})
	if total != 1 || erro == nil || !strings.Contains(erro.Error(), plano[1].Versao+"_segunda") || len(sessao.executadas) != 2 {
		teste.Fatal(total, erro, sessao.executadas)
	}
}

func TestIntegridadeAntesDoPrimeiroSQL(teste *testing.T) {
	if calcularChecksum([]byte("abc")) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		teste.Fatal("SHA-256 inválido")
	}
	motor, sessao, plano := prepararMotor(teste)
	ultima := plano[2]
	sessao.registros = []Registro{registroTeste(ultima)}
	for _, arquivo := range []struct {
		caminho, soma string
		dados         []byte
	}{{ultima.ArquivoUp, ultima.Checksum, ultima.SQLUp}, {ultima.ArquivoDown, ultima.ChecksumDown, ultima.SQLDown}} {
		alterado := append(slices.Clone(arquivo.dados), '\r', '\n')
		if erro := os.WriteFile(arquivo.caminho, alterado, 0600); erro != nil {
			teste.Fatal(erro)
		}
		_, erro := motor.Executar(teste.Context(), Operacao{Limite: 1})
		if erro == nil || !strings.Contains(erro.Error(), arquivo.soma) || !strings.Contains(erro.Error(), calcularChecksum(alterado)) || len(sessao.executadas) > 0 {
			teste.Fatal(erro)
		}
		if erro := os.WriteFile(arquivo.caminho, arquivo.dados, 0600); erro != nil {
			teste.Fatal(erro)
		}
	}
	if erro := os.Remove(ultima.ArquivoDown); erro != nil {
		teste.Fatal(erro)
	}
	if _, erro := motor.Estado(teste.Context()); !errors.Is(erro, ErroDownAusente) {
		teste.Fatal(erro)
	}
	if erro := os.Remove(ultima.ArquivoUp); erro != nil {
		teste.Fatal(erro)
	}
	if _, erro := motor.Estado(teste.Context()); erro == nil || !strings.Contains(erro.Error(), ultima.Versao) {
		teste.Fatal(erro)
	}
}

func (sessao *sessaoTeste) Ajustar(_ context.Context, ajustes []Ajuste) error {
	sessao.ajustes = append(sessao.ajustes, ajustes...)
	return nil
}
