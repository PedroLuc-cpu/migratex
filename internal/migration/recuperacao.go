package migration

import (
	"context"
	"fmt"
)

type Ajuste struct {
	Etapa                     Etapa
	Anterior, Destino, Origem string
}

type Pedido struct {
	Baseline        bool
	Versao, Destino string
	Confirmar       func(context.Context, string) error
}

func (motor Motor) Validar(ctx context.Context, estrito bool) (Relatorio, error) {
	consulta, cancelar := context.WithTimeout(ctx, motor.TempoLimite)
	defer cancelar()
	registros, erro := motor.Sessao.Historico(consulta, 0)
	if erro != nil {
		return Relatorio{}, fmt.Errorf("consultar histórico: %w", erro)
	}
	resumo := Validar(consulta, motor.Diretorio, registros, estrito)
	return resumo, resumo.Erro()
}

func (motor Motor) Ajustar(ctx context.Context, pedido Pedido) (int, error) {
	consulta, cancelar := context.WithTimeout(ctx, motor.TempoLimite)
	defer cancelar()
	registros, erro := motor.Sessao.Historico(consulta, 0)
	if erro != nil {
		return 0, fmt.Errorf("consultar histórico: %w", erro)
	}
	resumo := inspecionar(consulta, motor.Diretorio, registros, false, !pedido.Baseline)
	if erro := resumo.Erro(); erro != nil {
		return 0, erro
	}
	ajustes, pergunta, erro := planejarAjuste(resumo, pedido)
	if erro != nil || len(ajustes) == 0 {
		return 0, erro
	}
	if pedido.Confirmar == nil {
		return 0, fmt.Errorf("confirmação obrigatória: %s", pergunta)
	}
	espera, encerrar := context.WithTimeout(ctx, motor.TempoLimite)
	defer encerrar()
	if erro := pedido.Confirmar(espera, pergunta); erro != nil {
		return 0, erro
	}
	if erro := espera.Err(); erro != nil {
		return 0, erro
	}
	gravacao, parar := context.WithTimeout(ctx, motor.TempoLimite)
	defer parar()
	if erro := motor.Sessao.Ajustar(gravacao, ajustes); erro != nil {
		return 0, fmt.Errorf("atualizar histórico: %w", erro)
	}
	return len(ajustes), nil
}

func planejarAjuste(resumo Relatorio, pedido Pedido) ([]Ajuste, string, error) {
	plano := resumo.Plano
	if len(plano) == 0 {
		return nil, "", fmt.Errorf("nenhuma migration disponível")
	}
	indice := -1
	for i, etapa := range plano {
		if etapa.Versao == pedido.Versao {
			indice = i
		}
	}
	if pedido.Versao != "" && indice < 0 {
		return nil, "", fmt.Errorf("versão inexistente: %s", pedido.Versao)
	}
	if pedido.Baseline {
		if resumo.Aplicadas+resumo.Incompletas > 0 {
			return nil, "", fmt.Errorf("baseline exige histórico vazio")
		}
		if indice < 0 {
			indice = len(plano) - 1
		}
		var ajustes []Ajuste
		for _, etapa := range plano[:indice+1] {
			ajustes = append(ajustes, Ajuste{etapa, Pendente, Aplicada, "baseline"})
		}
		return ajustes, fmt.Sprintf("Registrar %d migrations até %s como aplicadas, sem executar SQL nem verificar o schema?", len(ajustes), plano[indice].Versao), nil
	}
	if indice < 0 {
		if resumo.Incompletas != 1 {
			return nil, "", fmt.Errorf("informe --version: %d migrations dirty", resumo.Incompletas)
		}
		for i, etapa := range plano {
			if etapa.Registro != nil && etapa.Registro.Estado == Incompleta {
				indice = i
				break
			}
		}
	}
	etapa := plano[indice]
	anterior := Pendente
	if etapa.Registro != nil {
		anterior = etapa.Registro.Estado
	}
	if pedido.Destino != Aplicada && pedido.Destino != Pendente {
		return nil, "", fmt.Errorf("%s_%s está em %s; após inspecionar o banco, escolha --mark-applied ou --mark-rolled-back", etapa.Versao, etapa.Nome, anterior)
	}
	if anterior == pedido.Destino {
		return nil, "", nil
	}
	if resumo.Incompletas > 0 && anterior != Incompleta {
		return nil, "", fmt.Errorf("resolva primeiro a versão dirty")
	}
	acao := "o SQL foi aplicado e o banco está no estado esperado"
	if pedido.Destino == Pendente {
		if indice+1 < len(plano) && plano[indice+1].Registro != nil {
			return nil, "", fmt.Errorf("reverta primeiro as versões posteriores")
		}
		acao = "as alterações foram revertidas manualmente"
	} else if indice > 0 && !plano[indice-1].Aplicada {
		return nil, "", fmt.Errorf("regularize primeiro as versões anteriores")
	}
	pergunta := fmt.Sprintf("%s_%s: %s → %s. Confirma que %s?", etapa.Versao, etapa.Nome, anterior, pedido.Destino, acao)
	return []Ajuste{{etapa, anterior, pedido.Destino, "repair"}}, pergunta, nil
}
