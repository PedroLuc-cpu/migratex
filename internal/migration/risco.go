package migration

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

type Politica struct {
	ConfirmarSempre, Bloquear bool
	Avisar                    func(string)
}

func letraSQL(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 128
}

// Extrai apenas palavras e delimitadores para triagem. Nunca reescreve o script enviado.
func analisarSQL(sql []byte) ([]string, error) {
	var riscos, palavras []string
	avaliar := func() error {
		if len(palavras) == 0 {
			return nil
		}
		operacao, erro := classificar(palavras)
		if operacao != "" {
			riscos = append(riscos, operacao)
		}
		palavras = nil
		return erro
	}
	for i := 0; i < len(sql); {
		c := sql[i]
		switch {
		case c == 0:
			return nil, fmt.Errorf("SQL contém byte nulo")
		case c == ';':
			if erro := avaliar(); erro != nil {
				return nil, erro
			}
			i++
		case bytes.HasPrefix(sql[i:], []byte("--")):
			for i < len(sql) && sql[i] != '\n' && sql[i] != '\r' {
				i++
			}
		case bytes.HasPrefix(sql[i:], []byte("/*")):
			i += 2
			nivel := 1
			for i < len(sql) && nivel > 0 {
				switch {
				case bytes.HasPrefix(sql[i:], []byte("/*")):
					nivel++
					i += 2
				case bytes.HasPrefix(sql[i:], []byte("*/")):
					nivel--
					i += 2
				default:
					i++
				}
			}
			if nivel != 0 {
				return nil, fmt.Errorf("comentário SQL não terminado")
			}
		case c == '\'' || c == '"':
			inicio := i
			i++
			for {
				if i == len(sql) {
					return nil, fmt.Errorf("literal ou identificador SQL não terminado")
				}
				if sql[i] == '\\' && c == '\'' && inicio > 0 && (sql[inicio-1] == 'E' || sql[inicio-1] == 'e') && i+1 < len(sql) {
					i += 2
					continue
				}
				i++
				if sql[i-1] != c {
					continue
				}
				if i < len(sql) && sql[i] == c {
					i++
					continue
				}
				break
			}
			if c == '"' {
				palavras = append(palavras, fmt.Sprintf("%q", sql[inicio+1:i-1]))
			} else {
				palavras = append(palavras, "<literal>")
			}
		case c == '$':
			fim := i + 1
			for fim < len(sql) && (letraSQL(sql[fim]) || sql[fim] >= '0' && sql[fim] <= '9') {
				fim++
			}
			if fim >= len(sql) || sql[fim] != '$' {
				palavras = append(palavras, "?")
				i++
				continue
			}
			tag := sql[i : fim+1]
			posicao := bytes.Index(sql[fim+1:], tag)
			if posicao < 0 {
				return nil, fmt.Errorf("bloco SQL não terminado")
			}
			i = fim + 1 + posicao + len(tag)
			palavras = append(palavras, "<bloco>")
		case letraSQL(c):
			inicio := i
			for i < len(sql) && (letraSQL(sql[i]) || sql[i] >= '0' && sql[i] <= '9' || sql[i] == '$') {
				i++
			}
			palavras = append(palavras, strings.ToUpper(string(sql[inicio:i])))
		case c <= ' ':
			i++
		default:
			palavras = append(palavras, string(c))
			i++
		}
	}
	if erro := avaliar(); erro != nil {
		return nil, erro
	}
	return riscos, nil
}

func classificar(palavras []string) (string, error) {
	if len(palavras) == 2 && palavras[0] == "SELECT" && palavras[1] == "<literal>" {
		return "", nil
	}
	switch palavras[0] {
	case "BEGIN", "COMMIT", "END", "ABORT", "ROLLBACK", "START", "PREPARE", "SAVEPOINT", "RELEASE", "DISCARD":
		return "", fmt.Errorf("controle de transação ou sessão reservado ao MigrateX: %s", palavras[0])
	}
	for _, palavra := range palavras {
		if strings.HasPrefix(strings.ToUpper(strings.Trim(palavra, "\"")), "PG_ADVISORY_UNLOCK") {
			return "", fmt.Errorf("liberação de lock reservada ao MigrateX")
		}
	}
	for i, palavra := range palavras {
		switch palavra {
		case "DROP", "TRUNCATE", "DELETE", "UPDATE", "MERGE":
			fim := min(i+5, len(palavras))
			return strings.Join(palavras[i:fim], " "), nil
		case "EXECUTE", "CALL", "DO", "<bloco>", "REPLACE", "CASCADE", "SELECT", "AS", "LIKE", "INHERITS":
			return "efeitos não determinados (" + palavra + ")", nil
		}
	}
	if len(palavras) > 1 && palavras[0] == "CREATE" {
		switch palavras[1] {
		case "TABLE", "INDEX", "SCHEMA", "SEQUENCE", "TYPE":
			return "", nil
		}
	}
	return "operação não classificada; revise o SQL", nil
}

func (motor Motor) verificarRiscos(ctx context.Context, op Operacao, fila []Etapa) error {
	if len(fila) == 0 {
		return nil
	}
	precisa := motor.Seguranca.ConfirmarSempre || op.Reverter && len(fila) > 1
	for _, etapa := range fila {
		if erro := ctx.Err(); erro != nil {
			return erro
		}
		sql := etapa.SQLUp
		if op.Reverter {
			sql = etapa.SQLDown
		}
		riscos, erro := analisarSQL(sql)
		if erro != nil {
			return fmt.Errorf("%s_%s: %w", etapa.Versao, etapa.Nome, erro)
		}
		for _, risco := range riscos {
			aviso := fmt.Sprintf("%s_%s: %s. Risco de perda de dados", etapa.Versao, etapa.Nome, risco)
			if motor.Seguranca.Bloquear {
				return fmt.Errorf("operação bloqueada: %s", aviso)
			}
			if motor.Seguranca.Avisar != nil {
				motor.Seguranca.Avisar(aviso)
			}
			precisa = true
		}
	}
	if !precisa {
		return nil
	}
	if op.Confirmar == nil {
		return fmt.Errorf("confirmação obrigatória para %d migrations", len(fila))
	}
	espera, cancelar := context.WithTimeout(ctx, motor.TempoLimite)
	defer cancelar()
	if erro := op.Confirmar(espera, len(fila)); erro != nil {
		return erro
	}
	return espera.Err()
}
