package migration

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"time"
)

type Registro struct {
	Versao, Nome, Checksum, ChecksumDown string
	AplicadaEm                           time.Time
	TempoMS                              int64
	Sucesso                              bool
}

type Etapa struct {
	Migracao
	Aplicada               bool
	Checksum, ChecksumDown string
	SQLUp, SQLDown         []byte
}

func calcularChecksum(conteudo []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(conteudo))
}

// Planejar lê os dois arquivos uma vez. A execução usa os mesmos bytes validados.
func Planejar(ctx context.Context, diretorio string, historico []Registro) ([]Etapa, error) {
	arquivos, erro := Descobrir(diretorio)
	if erro != nil {
		return nil, fmt.Errorf("descobrir migrations: %w", erro)
	}
	porVersao := make(map[string]Registro, len(historico))
	for _, registro := range historico {
		if !registro.Sucesso {
			return nil, fmt.Errorf("histórico inconsistente: falha em %s_%s", registro.Versao, registro.Nome)
		}
		porVersao[registro.Versao] = registro
	}
	plano := make([]Etapa, 0, len(arquivos))
	for _, arquivo := range arquivos {
		if erro := ctx.Err(); erro != nil {
			return nil, erro
		}
		registro, aplicada := porVersao[arquivo.Versao]
		etapa, erro := preparar(arquivo, registro, aplicada)
		if erro != nil {
			return nil, fmt.Errorf("%s_%s: %w", arquivo.Versao, arquivo.Nome, erro)
		}
		plano = append(plano, etapa)
		delete(porVersao, arquivo.Versao)
	}
	for _, registro := range porVersao {
		return nil, fmt.Errorf("arquivos ausentes para a migration aplicada %s_%s", registro.Versao, registro.Nome)
	}
	return plano, ctx.Err()
}

func preparar(arquivo Migracao, registro Registro, aplicada bool) (Etapa, error) {
	if len(arquivo.Nome) > 255 {
		return Etapa{}, fmt.Errorf("nome excede 255 caracteres")
	}
	if aplicada && registro.Nome != arquivo.Nome {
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
	etapa := Etapa{Migracao: arquivo, Aplicada: aplicada, SQLUp: up, SQLDown: down, Checksum: calcularChecksum(up), ChecksumDown: calcularChecksum(down)}
	if aplicada {
		if registro.Checksum != etapa.Checksum {
			return Etapa{}, fmt.Errorf("checksum UP divergente: armazenado %s, atual %s", registro.Checksum, etapa.Checksum)
		}
		if registro.ChecksumDown != etapa.ChecksumDown {
			return Etapa{}, fmt.Errorf("checksum DOWN divergente: armazenado %s, atual %s", registro.ChecksumDown, etapa.ChecksumDown)
		}
	}
	return etapa, nil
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
