package studio

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

// O leitor consome um comando por vez. Literais e corpos de rotinas nunca
// fazem parte da representação persistida.
type lexico struct {
	*bufio.Reader
	escapes bool
	latin   bool
}

func (l *lexico) atual() byte {
	b, _ := l.Peek(1)
	if len(b) == 0 {
		return 0
	}
	return b[0]
}
func (l *lexico) pularLinha() error {
	for {
		_, e := l.ReadSlice('\n')
		if e != bufio.ErrBufferFull {
			return e
		}
	}
}
func (l *lexico) copiar() error {
	if e := l.pularLinha(); e != nil {
		return io.ErrUnexpectedEOF
	}
	for {
		parte, e := l.ReadSlice('\n')
		if e == bufio.ErrBufferFull {
			if l.pularLinha() != nil {
				return io.ErrUnexpectedEOF
			}
			continue
		}
		if bytes.Equal(bytes.TrimRight(parte, "\r\n"), []byte(`\.`)) {
			return nil
		}
		if e != nil {
			return io.ErrUnexpectedEOF
		}
	}
}
func letra(b byte) bool   { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_' || b >= 128 }
func alfanum(b byte) bool { return letra(b) || b >= '0' && b <= '9' }
func (l *lexico) aspas(del byte, escape bool) (string, error) {
	var b strings.Builder
	for {
		v, e := l.ReadByte()
		if e != nil {
			return "", io.ErrUnexpectedEOF
		}
		if v == del {
			if l.atual() != del {
				break
			}
			l.Discard(1)
		} else if v == '\\' && escape {
			if _, e = l.ReadByte(); e != nil {
				return "", io.ErrUnexpectedEOF
			}
		}
		if del == '"' {
			if b.Len() > 256 {
				return "", io.ErrShortBuffer
			}
			b.WriteByte(v)
		}
	}
	if del == '"' {
		return `"` + strings.ReplaceAll(b.String(), `"`, `""`) + `"`, nil
	}
	return "'…'", nil
}
func (l *lexico) dolar() (string, error) {
	b, _ := l.Peek(258)
	for i, v := range b {
		if v == '$' {
			marca := []byte("$" + string(b[:i+1]))
			l.Discard(i + 1)
			for {
				x, e := l.ReadByte()
				if e != nil {
					return "", io.ErrUnexpectedEOF
				}
				if x == '$' {
					p, _ := l.Peek(len(marca) - 1)
					if bytes.Equal(p, marca[1:]) {
						l.Discard(len(p))
						return "'…'", nil
					}
				}
			}
		}
		if !alfanum(v) || i == 0 && !letra(v) {
			return "$", nil
		}
	}
	return "", io.ErrShortBuffer
}
func (l *lexico) token() (string, error) {
	for {
		b, e := l.ReadByte()
		if e != nil {
			return "", e
		}
		switch {
		case b == 0:
			return "", errors.New("byte inválido")
		case b <= ' ':
			continue
		case b == '-' && l.atual() == '-':
			if e = l.pularLinha(); e != nil {
				return "", e
			}
		case b == '/' && l.atual() == '*':
			l.Discard(1)
			for n := 1; n > 0; {
				x, e := l.ReadByte()
				if e != nil {
					return "", io.ErrUnexpectedEOF
				}
				if x == '/' && l.atual() == '*' {
					l.Discard(1)
					n++
				} else if x == '*' && l.atual() == '/' {
					l.Discard(1)
					n--
				}
			}
		case b == '\\':
			linha, e := l.ReadSlice('\n')
			if e != nil && e != io.EOF {
				return "", e
			}
			partes := strings.Fields(string(linha))
			if len(partes) == 2 && len(partes[1]) <= 256 && (partes[0] == "connect" || partes[0] == "c") && !strings.ContainsAny(partes[1], "=:/@") {
				return "\x00" + partes[1], nil
			}
			if len(partes) > 0 && (partes[0] == "restrict" || partes[0] == "unrestrict") {
				continue
			}
			return "\x00", nil
		case b == '$':
			return l.dolar()
		case b == '"' || b == 39:
			return l.aspas(b, l.escapes && b == 39)
		case (b == 'e' || b == 'E') && l.atual() == 39:
			l.Discard(1)
			return l.aspas(39, true)
		case alfanum(b):
			v := []byte{b}
			for alfanum(l.atual()) || l.atual() == '$' {
				if len(v) > 4096 {
					return "", io.ErrShortBuffer
				}
				x, _ := l.ReadByte()
				v = append(v, x)
			}
			for i, x := range v {
				if x >= 'A' && x <= 'Z' {
					v[i] += 32
				}
			}
			return string(v), nil
		default:
			return string(b), nil
		}
	}
}
func (c *coletor) sql(r io.Reader, global bool) error {
	l := lexico{Reader: bufio.NewReaderSize(r, 65536)}
	cab, _ := l.Peek(8192)
	cab = bytes.TrimPrefix(cab, []byte("\xef\xbb\xbf"))
	if p, _ := l.Peek(3); bytes.Equal(p, []byte("\xef\xbb\xbf")) {
		l.Discard(3)
	}
	if bytes.Contains(cab, []byte("SET client_encoding = 'LATIN1';")) {
		c.alerta("Aviso", "LATIN1 declarado. Identificadores serão convertidos para UTF-8.")
		l.latin = true
	}
	s := leitorSQL{c: c, indice: map[chaveSQL]int{}, pendentes: map[int][]chaveSQL{}}
	if global {
		c.alerta("Informação", "Objetos anteriores a uma conexão pertencem ao escopo global. Blocos de conexão complexos não são atribuídos a um banco.")
	}
	var partes []string
	tamanho := 0
	for !c.interrompido {
		v, e := l.token()
		if e != nil {
			if e != io.EOF || len(partes) > 0 {
				c.NaoSuportados++
				c.alerta("Aviso", "Leitura parcial. Comando incompleto, codificação inválida ou limite léxico atingido.")
			}
			break
		}
		if l.latin {
			var texto strings.Builder
			for _, b := range []byte(v) {
				texto.WriteRune(rune(b))
			}
			v = texto.String()
		}
		if !utf8.ValidString(v) {
			c.alerta("Aviso", "Identificador fora de UTF-8. Comando omitido.")
			s.invalido = true
		}
		if strings.HasPrefix(v, "\x00") {
			if len(partes) > 0 || v == "\x00" || s.invalido {
				c.alerta("Aviso", "Metacomando não reconhecido. Escopo de banco desconhecido.")
				s.banco = ""
				c.NaoSuportados++
			} else {
				s.banco = v[1:]
			}
			partes = nil
			tamanho = 0
			s.invalido = false
			continue
		}
		if v != ";" {
			tamanho += len(v)
			if tamanho > 1<<20 || len(partes) > 65536 {
				c.alerta("Aviso", "Análise interrompida em comando acima do limite.")
				c.NaoSuportados++
				break
			}
			partes = append(partes, v)
			continue
		}
		if len(partes) == 0 {
			continue
		}
		if partes[0] == "copy" && achar(partes, "from", "stdin") >= 0 {
			if l.copiar() != nil {
				c.alerta("Aviso", "Bloco COPY incompleto.")
				c.NaoSuportados++
				break
			}
		} else if !s.invalido {
			if comeca(partes, "set", "standard_conforming_strings") {
				l.escapes = partes[len(partes)-1] == "off"
			}
			s.comando(partes)
		} else {
			c.NaoSuportados++
		}
		partes = nil
		tamanho = 0
		s.invalido = false
	}
	s.resolver()
	c.alerta("Informação", "SQL normalizado com literais e corpos omitidos. Vínculos estáticos podem ser incompletos. Não há validação de sintaxe pelo servidor.")
	return nil
}
