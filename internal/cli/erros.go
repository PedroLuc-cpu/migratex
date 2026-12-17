package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func semArgumentos(comando *cobra.Command, argumentos []string) error {
	if len(argumentos) > 0 {
		return fmt.Errorf("o comando %q não aceita argumentos", comando.Name())
	}
	return nil
}

func exigirNome(_ *cobra.Command, argumentos []string) error {
	if len(argumentos) != 1 {
		return fmt.Errorf("informe apenas um nome de migration, por exemplo: migrate create criar_usuarios")
	}
	return nil
}

// MensagemErro traduz os diagnósticos externos apenas na saída da CLI.
func MensagemErro(erro error) string {
	var desconhecida *pflag.NotExistError
	var semValor *pflag.ValueRequiredError
	var invalida *pflag.InvalidValueError
	var sintaxe *pflag.InvalidSyntaxError
	var arquivo *fs.PathError
	mensagem := erro.Error()
	switch {
	case errors.Is(erro, context.Canceled):
		return "operação cancelada"
	case errors.Is(erro, context.DeadlineExceeded):
		return "tempo limite da operação excedido"
	case errors.As(erro, &desconhecida):
		if nome := desconhecida.GetSpecifiedName(); nome != "" {
			return "opção desconhecida: --" + nome
		}
		return "opção desconhecida: -" + desconhecida.GetSpecifiedShortnames()
	case errors.As(erro, &semValor):
		return "informe um valor para a opção --" + semValor.GetFlag().Name
	case errors.As(erro, &invalida):
		return "valor inválido para a opção --" + invalida.GetFlag().Name
	case errors.As(erro, &sintaxe):
		return "sintaxe inválida para a opção " + sintaxe.GetSpecifiedFlag()
	case strings.HasPrefix(mensagem, "unknown command "):
		nome, _, _ := strings.Cut(strings.TrimPrefix(mensagem, "unknown command "), " for ")
		return fmt.Sprintf("comando desconhecido %s. Consulte migrate --help", nome)
	case errors.As(erro, &arquivo):
		motivo := arquivo.Err.Error()
		switch {
		case errors.Is(arquivo, fs.ErrNotExist):
			motivo = "caminho não encontrado"
		case errors.Is(arquivo, fs.ErrExist):
			motivo = "já existe"
		case errors.Is(arquivo, fs.ErrPermission):
			motivo = "permissão negada"
		case errors.Is(arquivo, fs.ErrInvalid):
			motivo = "caminho ou operação inválida"
		}
		return strings.Replace(mensagem, arquivo.Error(), arquivo.Path+": "+motivo, 1)
	}
	return mensagem
}
