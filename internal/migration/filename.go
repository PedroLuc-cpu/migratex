package migration

import (
	"fmt"
	"strings"
)

func nomeValido(nome string) bool {
	if nome == "" || nome[0] < 'a' || nome[0] > 'z' || strings.HasSuffix(nome, "_") || strings.Contains(nome, "__") {
		return false
	}
	for _, caractere := range nome {
		if !(caractere >= 'a' && caractere <= 'z' || caractere >= '0' && caractere <= '9' || caractere == '_') {
			return false
		}
	}
	return true
}

func normalizarNome(nomeOriginal string) (string, error) {
	nome := strings.ReplaceAll(strings.Join(strings.Fields(strings.ToLower(nomeOriginal)), "_"), "-", "_")
	if !nomeValido(nome) {
		return "", fmt.Errorf("nome de migration inválido %q: comece com uma letra e use apenas letras de a a z, números e sublinhados simples entre palavras", nomeOriginal)
	}
	return nome, nil
}

func analisarNomeArquivo(arquivo string) (string, string, string, error) {
	versao, restante, _ := strings.Cut(arquivo, "_")
	nome, sufixo, _ := strings.Cut(restante, ".")
	if !versaoValida(versao) || !nomeValido(nome) || (sufixo != "up.sql" && sufixo != "down.sql") {
		return "", "", "", fmt.Errorf("%w: %s", ErroArquivoInvalido, arquivo)
	}
	return versao, nome, sufixo, nil
}
