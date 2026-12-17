package migration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"
)

const (
	Aplicada   = "applied"
	Incompleta = "dirty"
	Pendente   = "pending"
)

type Registro struct {
	Estado, Origem, Direcao, Motivo      string
	Inicio                               time.Time
	Versao, Nome, Checksum, ChecksumDown string
	AplicadaEm                           time.Time
	TempoMS                              int64
	Sucesso                              bool
}

type Etapa struct {
	Registro *Registro
	Migracao
	Aplicada               bool
	Checksum, ChecksumDown string
	SQLUp, SQLDown         []byte
}

func calcularChecksum(conteudo []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(conteudo))
}

type Relatorio struct {
	Plano                                          []Etapa
	Aplicadas, Pendentes, Incompletas, Divergentes int
	Problemas                                      []error
}

func (relatorio Relatorio) Erro() error { return errors.Join(relatorio.Problemas...) }

func Planejar(ctx context.Context, diretorio string, historico []Registro) ([]Etapa, error) {
	relatorio := Validar(ctx, diretorio, historico, false)
	if erro := relatorio.Erro(); erro != nil {
		return nil, erro
	}
	return relatorio.Plano, nil
}

func (registro Registro) validar() error {
	if !versaoValida(registro.Versao) || !nomeValido(registro.Nome) || registro.TempoMS < 0 || registro.AplicadaEm.IsZero() || registro.Inicio.IsZero() {
		return fmt.Errorf("registro incompleto")
	}
	for _, soma := range []string{registro.Checksum, registro.ChecksumDown} {
		if _, erro := hex.DecodeString(soma); erro != nil || len(soma) != 64 {
			return fmt.Errorf("checksum ausente ou inválido")
		}
	}
	switch registro.Origem {
	case "migration", "baseline", "repair":
	default:
		return fmt.Errorf("origem de execução incompatível")
	}
	switch registro.Estado {
	case Aplicada:
		if registro.Sucesso && registro.Direcao == "" && registro.Motivo == "" {
			return nil
		}
	case Incompleta:
		if !registro.Sucesso && (registro.Direcao == "UP" || registro.Direcao == "DOWN") {
			return nil
		}
	}
	return fmt.Errorf("estado de execução incompatível com o histórico")
}

func Validar(ctx context.Context, diretorio string, historico []Registro, estrito bool) Relatorio {
	return inspecionar(ctx, diretorio, historico, estrito, false)
}

// Durante repair, dirty é um estado a ser resolvido. Os demais erros continuam bloqueantes.
func inspecionar(ctx context.Context, diretorio string, historico []Registro, estrito, recuperacao bool) Relatorio {
	var resumo Relatorio
	adicionar := func(erro error) { resumo.Problemas = append(resumo.Problemas, erro) }
	porVersao := make(map[string]*Registro, len(historico))
	for i := range historico {
		registro := &historico[i]
		if porVersao[registro.Versao] != nil {
			adicionar(fmt.Errorf("%w: %s", ErroVersaoDuplicada, registro.Versao))
			continue
		}
		porVersao[registro.Versao] = registro
		if erro := registro.validar(); erro != nil {
			adicionar(fmt.Errorf("%s_%s: %w", registro.Versao, registro.Nome, erro))
		}
		if registro.Estado == Incompleta {
			resumo.Incompletas++
			if !recuperacao {
				adicionar(fmt.Errorf("%s_%s: dirty (%s) %s. Inspecione o banco antes de usar repair", registro.Versao, registro.Nome, registro.Direcao, registro.Motivo))
			}
		} else {
			resumo.Aplicadas++
		}
	}
	arquivos, erro := Descobrir(diretorio)
	if erro != nil {
		adicionar(fmt.Errorf("descobrir migrations: %w", erro))
		return resumo
	}
	var anterior time.Time
	var lacuna string
	for _, arquivo := range arquivos {
		if erro := ctx.Err(); erro != nil {
			adicionar(erro)
			return resumo
		}
		registro := porVersao[arquivo.Versao]
		delete(porVersao, arquivo.Versao)
		etapa, erro := preparar(arquivo, registro)
		if erro != nil {
			adicionar(fmt.Errorf("%s_%s: %w", arquivo.Versao, arquivo.Nome, erro))
			continue
		}
		resumo.Plano = append(resumo.Plano, etapa)
		if registro == nil {
			resumo.Pendentes++
			if lacuna == "" {
				lacuna = arquivo.Versao
			}
			continue
		}
		if lacuna != "" {
			adicionar(fmt.Errorf("fora de ordem: %s registrada após a versão pendente %s", arquivo.Versao, lacuna))
		}
		if registro.AplicadaEm.Before(anterior) {
			adicionar(fmt.Errorf("ordem de aplicação inconsistente em %s", arquivo.Versao))
		}
		anterior = registro.AplicadaEm
		if registro.Estado == Incompleta && lacuna == "" && !recuperacao {
			lacuna = arquivo.Versao
		}
		if erro := etapa.integridade(); erro != nil {
			resumo.Divergentes++
			adicionar(erro)
		}
	}
	for _, registro := range porVersao {
		adicionar(fmt.Errorf("arquivos ausentes para a migration aplicada %s_%s", registro.Versao, registro.Nome))
	}
	if estrito && resumo.Pendentes > 0 {
		adicionar(fmt.Errorf("modo estrito: %d migrations pendentes", resumo.Pendentes))
	}
	if erro := ctx.Err(); erro != nil {
		adicionar(erro)
	}
	return resumo
}

func preparar(arquivo Migracao, registro *Registro) (Etapa, error) {
	if len(arquivo.Nome) > 255 {
		return Etapa{}, fmt.Errorf("nome excede 255 caracteres")
	}
	if registro != nil && registro.Nome != arquivo.Nome {
		return Etapa{}, fmt.Errorf("nome diferente do histórico: %s", registro.Nome)
	}
	up, erro := os.ReadFile(arquivo.ArquivoUp)
	if erro != nil {
		return Etapa{}, fmt.Errorf("ler UP: %w", erro)
	}
	down, erro := os.ReadFile(arquivo.ArquivoDown)
	if erro != nil {
		return Etapa{}, fmt.Errorf("ler DOWN: %w", erro)
	}
	etapa := Etapa{Migracao: arquivo, Registro: registro, Aplicada: registro != nil && registro.Estado == Aplicada, SQLUp: up, SQLDown: down, Checksum: calcularChecksum(up), ChecksumDown: calcularChecksum(down)}
	return etapa, nil
}

func (etapa Etapa) integridade() error {
	var erros []error
	for _, par := range []struct{ direcao, gravado, atual string }{
		{"UP", etapa.Registro.Checksum, etapa.Checksum}, {"DOWN", etapa.Registro.ChecksumDown, etapa.ChecksumDown},
	} {
		if par.gravado != par.atual {
			erros = append(erros, fmt.Errorf("%s_%s: checksum %s divergente: armazenado %s, atual %s. Compare com o controle de versão e restaure o arquivo original", etapa.Versao, etapa.Nome, par.direcao, par.gravado, par.atual))
		}
	}
	return errors.Join(erros...)
}

func selecionar(plano []Etapa, reverter bool, limite int) []Etapa {
	var selecionadas []Etapa
	for _, etapa := range plano {
		if etapa.Aplicada == reverter {
			selecionadas = append(selecionadas, etapa)
		}
	}
	if reverter {
		slices.Reverse(selecionadas)
	}
	if limite > 0 && limite < len(selecionadas) {
		selecionadas = selecionadas[:limite]
	}
	return selecionadas
}
