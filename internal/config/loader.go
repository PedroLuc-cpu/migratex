package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Carregar expande as variáveis da string de conexão sem abrir o banco de dados.
func Carregar(caminho string) (Configuracao, error) {
	configuracao, erro := CarregarLocal(caminho)
	if erro != nil {
		return Configuracao{}, erro
	}
	var variavelAusente string
	configuracao.BancoDeDados.StringConexao = os.Expand(configuracao.BancoDeDados.StringConexao, func(chave string) string {
		valor := os.Getenv(chave)
		if valor == "" {
			variavelAusente = chave
		}
		return valor
	})
	if variavelAusente != "" {
		return Configuracao{}, fmt.Errorf("%s: database.dsn: a variável de ambiente %s não foi definida ou está vazia", caminho, variavelAusente)
	}
	if strings.TrimSpace(configuracao.BancoDeDados.StringConexao) == "" {
		return Configuracao{}, fmt.Errorf("%s: o campo database.dsn está vazio", caminho)
	}
	return configuracao, nil
}

// CarregarLocal valida o documento sem exigir credenciais do banco de dados.
func CarregarLocal(caminho string) (Configuracao, error) {
	dados, erro := os.ReadFile(caminho)
	if erro != nil {
		return Configuracao{}, fmt.Errorf("não foi possível ler a configuração: %w", erro)
	}
	var configuracao Configuracao
	configuracao.Execucao.Transacao = true
	configuracao.Seguranca.ExigirConfirmacao = true
	decodificador := yaml.NewDecoder(bytes.NewReader(dados))
	decodificador.KnownFields(true)
	if erro := decodificador.Decode(&configuracao); erro != nil {
		return Configuracao{}, erroYAML{caminho, erro}
	}
	if erro := decodificador.Decode(new(any)); erro != io.EOF {
		if erro != nil {
			return Configuracao{}, erroYAML{caminho, erro}
		}
		return Configuracao{}, fmt.Errorf("%s: o arquivo deve conter um único documento YAML", caminho)
	}
	if erro := configuracao.validar(); erro != nil {
		return Configuracao{}, fmt.Errorf("%s: %w", caminho, erro)
	}
	if !filepath.IsAbs(configuracao.Migracoes.Diretorio) {
		configuracao.Migracoes.Diretorio = filepath.Join(filepath.Dir(caminho), configuracao.Migracoes.Diretorio)
	}
	return configuracao, nil
}

// O leitor YAML pode incluir valores sensíveis nos diagnósticos originais.
type erroYAML struct {
	caminho string
	causa   error
}

func (falha erroYAML) Unwrap() error { return falha.causa }

func (falha erroYAML) Error() string {
	mensagem := "YAML inválido em " + falha.caminho
	if errors.Is(falha.causa, io.EOF) {
		return mensagem + ": arquivo vazio"
	}
	detalhe := falha.causa.Error()
	if _, restante, ok := strings.Cut(detalhe, "line "); ok {
		if linha, _, ok := strings.Cut(restante, ":"); ok {
			if numero, erro := strconv.Atoi(linha); erro == nil {
				mensagem += fmt.Sprintf(", linha %d", numero)
			}
		}
	}
	switch {
	case strings.Contains(detalhe, "time.Duration"):
		return mensagem + ": execution.timeout deve ser uma duração, como 30s"
	case strings.Contains(detalhe, "not found in type"):
		return mensagem + ": campo desconhecido"
	case strings.Contains(detalhe, "already defined"):
		return mensagem + ": campo duplicado"
	case strings.Contains(detalhe, "into bool"):
		return mensagem + ": use true ou false"
	default:
		return mensagem + ": verifique a sintaxe, a indentação e os tipos dos valores"
	}
}
