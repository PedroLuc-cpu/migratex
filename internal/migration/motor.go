package migration

import (
	"context"
	"fmt"
	"time"
)

// Sessao representa uma operação com acesso exclusivo ao histórico.
type Sessao interface {
	Ajustar(context.Context, []Ajuste) error
	Historico(context.Context, int) ([]Registro, error)
	Executar(context.Context, Etapa, bool) error
}

type Motor struct {
	Seguranca   Politica
	Sessao      Sessao
	Diretorio   string
	TempoLimite time.Duration
}

func (motor Motor) Estado(ctx context.Context) ([]Etapa, error) {
	resumo, erro := motor.Validar(ctx, false)
	if erro != nil {
		return nil, erro
	}
	return resumo.Plano, nil
}

type Operacao struct {
	Revisar   func([]Etapa) error
	Reverter  bool
	Limite    int
	Confirmar func(context.Context, int) error
	Progresso func(Etapa, int, int, time.Duration)
}

func (motor Motor) Executar(ctx context.Context, op Operacao) (int, error) {
	if op.Limite < 0 {
		return 0, fmt.Errorf("limite de etapas inválido")
	}
	if op.Reverter && op.Limite == 0 {
		op.Limite = 1
	}
	plano, erro := motor.Estado(ctx)
	if erro != nil {
		return 0, erro
	}
	fila := selecionar(plano, op.Reverter, op.Limite)
	if op.Revisar != nil {
		if erro := op.Revisar(fila); erro != nil {
			return 0, erro
		}
	}
	if erro := motor.verificarRiscos(ctx, op, fila); erro != nil {
		return 0, erro
	}
	for indice, etapa := range fila {
		if erro := ctx.Err(); erro != nil {
			return indice, erro
		}
		inicio := time.Now()
		passo, cancelar := context.WithTimeout(ctx, motor.TempoLimite)
		erro := motor.Sessao.Executar(passo, etapa, op.Reverter)
		cancelar()
		if erro != nil {
			return indice, fmt.Errorf("%s_%s: %w", etapa.Versao, etapa.Nome, erro)
		}
		if op.Progresso != nil {
			op.Progresso(etapa, indice+1, len(fila), time.Since(inicio))
		}
	}
	return len(fila), nil
}
