package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pedroluc-cpu/migratex/internal/config"
	"github.com/spf13/cobra"
)

func comandoInicializar() *cobra.Command {
	var caminho string
	comando := &cobra.Command{
		Use:     "init",
		Short:   "Initialize a migration project",
		Example: "  migrate init\n  migrate init --path ./database",
		Args:    semArgumentos,
		RunE: func(comando *cobra.Command, argumentos []string) error {
			if erro := os.MkdirAll(caminho, 0755); erro != nil {
				return fmt.Errorf("não foi possível inicializar o projeto: %w", erro)
			}
			saida := comando.OutOrStdout()
			diretorio := filepath.Join(caminho, "migrations")
			criado := false
			if erro := os.Mkdir(diretorio, 0755); erro == nil {
				criado = true
				fmt.Fprintln(saida, "Created", diretorio)
			} else if !errors.Is(erro, os.ErrExist) {
				return erro
			} else if dados, erro := os.Stat(diretorio); erro != nil {
				return erro
			} else if !dados.IsDir() {
				return fmt.Errorf("%s não é um diretório", diretorio)
			}
			for _, item := range []struct{ nome, conteudo string }{{config.NomeArquivo, config.Modelo}, {".gitignore", ".env\n"}} {
				arquivo := filepath.Join(caminho, item.nome)
				arquivoCriado, erro := criarSeAusente(arquivo, item.conteudo)
				if erro != nil {
					return erro
				}
				if arquivoCriado {
					criado = true
					fmt.Fprintln(saida, "Created", arquivo)
				} else {
					fmt.Fprintln(saida, "Preserved", arquivo)
				}
			}
			if !criado {
				fmt.Fprintln(saida, "Project already initialized")
			}
			return nil
		},
	}
	comando.Flags().StringVar(&caminho, "path", ".", "Project directory")
	return comando
}

func criarSeAusente(caminho, conteudo string) (bool, error) {
	arquivo, erro := os.OpenFile(caminho, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if errors.Is(erro, os.ErrExist) {
		dados, erro := os.Stat(caminho)
		if erro != nil {
			return false, erro
		}
		if !dados.Mode().IsRegular() {
			return false, fmt.Errorf("%s não é um arquivo comum", caminho)
		}
		return false, nil
	}
	if erro != nil {
		return false, fmt.Errorf("não foi possível criar %s: %w", caminho, erro)
	}
	_, erro = arquivo.WriteString(conteudo)
	if erro = errors.Join(erro, arquivo.Close()); erro != nil {
		return false, errors.Join(erro, os.Remove(caminho))
	}
	return true, nil
}
