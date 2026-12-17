package migration

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func Descobrir(diretorio string) ([]Migracao, error) {
	entradas, erro := os.ReadDir(diretorio)
	if errors.Is(erro, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %w", ErroDiretorioInexistente, erro)
	}
	if erro != nil {
		return nil, fmt.Errorf("não foi possível ler as migrations: %w", erro)
	}
	// ReadDir ordena por nome. A largura fixa mantém arquivos da mesma versão juntos.
	var resultado []Migracao
	for _, entrada := range entradas {
		arquivo := entrada.Name()
		if !entrada.Type().IsRegular() {
			return nil, fmt.Errorf("%w: %s", ErroArquivoInvalido, arquivo)
		}
		if arquivo == ".gitkeep" {
			continue
		}
		versao, nome, sufixo, erro := analisarNomeArquivo(arquivo)
		if erro != nil {
			return nil, erro
		}
		if len(resultado) == 0 || resultado[len(resultado)-1].Versao != versao {
			resultado = append(resultado, Migracao{Versao: versao, Nome: nome})
		}
		migracao := &resultado[len(resultado)-1]
		if migracao.Nome != nome {
			return nil, fmt.Errorf("%w: %s (%s e %s)", ErroVersaoDuplicada, versao, migracao.Nome, nome)
		}
		if sufixo == "up.sql" {
			migracao.ArquivoUp = filepath.Join(diretorio, arquivo)
		} else {
			migracao.ArquivoDown = filepath.Join(diretorio, arquivo)
		}
	}
	for _, migracao := range resultado {
		if migracao.ArquivoUp == "" {
			return nil, fmt.Errorf("%w para %s", ErroUpAusente, migracao.ArquivoDown)
		}
		if migracao.ArquivoDown == "" {
			return nil, fmt.Errorf("%w para %s", ErroDownAusente, migracao.ArquivoUp)
		}
	}
	return resultado, nil
}
