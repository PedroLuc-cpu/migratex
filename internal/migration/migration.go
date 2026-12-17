package migration

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Migracao struct {
	Versao      string
	Nome        string
	ArquivoUp   string
	ArquivoDown string
}

type Erro string

func (erro Erro) Error() string { return string(erro) }

const (
	ErroArquivoInvalido      Erro = "arquivo de migration inválido"
	ErroVersaoDuplicada      Erro = "versão de migration duplicada"
	ErroDownAusente          Erro = "falta o arquivo DOWN"
	ErroUpAusente            Erro = "falta o arquivo UP"
	ErroDiretorioInexistente Erro = "diretório de migrations inexistente"
)

func Criar(diretorio, nomeOriginal string, instante time.Time) (Migracao, error) {
	nome, erro := normalizarNome(nomeOriginal)
	if erro != nil {
		return Migracao{}, erro
	}
	existentes, erro := Descobrir(diretorio)
	if erro != nil {
		return Migracao{}, erro
	}
	versao := instante.UTC().Format(formatoVersao)
	for _, migracao := range existentes {
		if migracao.Versao == versao {
			return Migracao{}, fmt.Errorf("%w: %s", ErroVersaoDuplicada, versao)
		}
	}
	base := filepath.Join(diretorio, versao+"_"+nome)
	migracao := Migracao{versao, nome, base + ".up.sql", base + ".down.sql"}
	if erro := migracao.gravarPar(); erro != nil {
		return Migracao{}, erro
	}
	return migracao, nil
}

func (migracao Migracao) gravarPar() error {
	if erro := migracao.gravar(migracao.ArquivoUp, "UP"); erro != nil {
		return erro
	}
	if erro := migracao.gravar(migracao.ArquivoDown, "DOWN"); erro != nil {
		return errors.Join(erro, os.Remove(migracao.ArquivoUp))
	}
	return nil
}

func (migracao Migracao) gravar(caminho, direcao string) error {
	arquivo, erro := os.OpenFile(caminho, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if erro != nil {
		return fmt.Errorf("não foi possível criar o arquivo %s: %w", direcao, erro)
	}
	_, erro = fmt.Fprintf(arquivo, "-- Migration: %s\n-- Version: %s\n-- Direction: %s\n\n", migracao.Nome, migracao.Versao, direcao)
	if erro = errors.Join(erro, arquivo.Close()); erro != nil {
		return fmt.Errorf("não foi possível gravar %s: %w", caminho, errors.Join(erro, os.Remove(caminho)))
	}
	return nil
}
