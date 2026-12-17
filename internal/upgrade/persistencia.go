package upgrade

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

func valido(id, prefixo string) bool {
	ok, _ := regexp.MatchString("^"+prefixo+"-[0-9a-f]{32}$", id)
	return ok
}

func (s Servico) salvar(id string, valor any) error {
	dados, erro := json.MarshalIndent(valor, "", "  ")
	if erro != nil {
		return fmt.Errorf("serializar registro: %w", erro)
	}
	arquivo, erro := os.CreateTemp(s.Pasta, ".salvar-")
	if erro != nil {
		return fmt.Errorf("criar registro: %w", erro)
	}
	defer os.Remove(arquivo.Name())
	_, erro = arquivo.Write(dados)
	if erro == nil {
		erro = arquivo.Sync()
	}
	if fechar := arquivo.Close(); erro == nil {
		erro = fechar
	}
	if erro != nil {
		return fmt.Errorf("gravar registro: %w", erro)
	}
	return os.Rename(arquivo.Name(), filepath.Join(s.Pasta, id+".json"))
}

func (s Servico) ler(id, prefixo string, destino any) error {
	if !valido(id, prefixo) {
		return fmt.Errorf("identificador %s inválido", prefixo)
	}
	dados, erro := os.ReadFile(filepath.Join(s.Pasta, id+".json"))
	if erro != nil {
		return fmt.Errorf("registro indisponível: %w", erro)
	}
	if json.Unmarshal(dados, destino) != nil {
		return fmt.Errorf("registro inválido")
	}
	return nil
}

func (s Servico) Plano(id string) (Plano, error) {
	var p Plano
	if erro := s.ler(id, "UP", &p); erro != nil {
		return p, erro
	}
	if p.ID != id || p.Assinatura != p.assinatura() {
		return Plano{}, fmt.Errorf("plano adulterado ou incompatível")
	}
	return p, nil
}
func (s Servico) Status(id string) (Operacao, error) {
	var op Operacao
	if erro := s.ler(id, "OP", &op); erro != nil {
		return op, erro
	}
	if op.ID != id || op.Plano.Assinatura != op.Plano.assinatura() {
		return Operacao{}, fmt.Errorf("operação inconsistente")
	}
	return op, nil
}

func (s Servico) reservar(nome, id string) error {
	arquivo, erro := os.OpenFile(filepath.Join(s.Pasta, nome), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if erro != nil {
		return fmt.Errorf("operação em conflito ou plano já utilizado; confira o estado persistido: %w", erro)
	}
	_, erro = arquivo.WriteString(id)
	if fechar := arquivo.Close(); erro == nil {
		erro = fechar
	}
	return erro
}
