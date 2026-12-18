package studio

import (
	"slices"
	"strings"
)

type chaveSQL struct{ banco, tipo, esquema, nome string }
type leitorSQL struct {
	c         *coletor
	banco     string
	invalido  bool
	indice    map[chaveSQL]int
	pendentes map[int][]chaveSQL
}

func comeca(v []string, p ...string) bool { return len(v) >= len(p) && slices.Equal(v[:len(p)], p) }
func achar(v []string, p ...string) int {
	for i := range v {
		if comeca(v[i:], p...) {
			return i
		}
	}
	return -1
}
func identificador(v string) bool { return v != "" && (letra(v[0]) || v[0] == '"') }
func (s *leitorSQL) chave(tipo string, v []string) (chaveSQL, int) {
	k := chaveSQL{banco: s.banco, tipo: tipo}
	if len(v) == 0 || !identificador(v[0]) {
		return k, 0
	}
	k.nome = v[0]
	if len(v) >= 3 && v[1] == "." && identificador(v[2]) {
		k.esquema, k.nome = k.nome, v[2]
		return k, 3
	}
	return k, 1
}
func (s *leitorSQL) inserir(k chaveSQL, v []string, parcial bool, refs ...chaveSQL) int {
	o := Entrada{Banco: k.banco, Tipo: k.tipo, Esquema: k.esquema, Nome: k.nome}
	if parcial {
		o.Cobertura = "Partial"
	}
	if len(v) > 0 {
		def := strings.Join(v, " ")
		if len(def) <= 4096 {
			o.Definicao = def + ";"
		} else {
			o.Cobertura = "Partial"
			o.Observacao = "Definição extensa omitida"
		}
	}
	i := s.c.adicionar(o)
	if i < 0 {
		return i
	}
	if _, ok := s.indice[k]; ok {
		s.indice[k] = -1
	} else {
		s.indice[k] = i
	}
	if len(refs) > 0 {
		s.pendentes[i] = refs
	}
	return i
}
func (s *leitorSQL) resolver() {
	for i, refs := range s.pendentes {
		o := &s.c.Objetos[i]
		for _, k := range refs {
			j, ok := s.indice[k]
			if !ok || j < 0 {
				o.Observacao = "Referência sem destino inequívoco no inventário"
				s.c.alerta("Aviso", "Há dependências sem destino inequívoco na seleção.")
				o.Cobertura = "Partial"
				continue
			}
			o.Dependencias = append(o.Dependencias, s.c.Objetos[j].ID)
		}
	}
}
func (s *leitorSQL) ignorar() {
	s.c.NaoSuportados++
	s.c.alerta("Aviso", "Há construções não interpretadas ou alvos ambíguos.")
}
func (s *leitorSQL) comando(v []string) {
	if len(v) < 2 {
		s.ignorar()
		return
	}
	switch v[0] {
	case "insert", "select", "begin", "commit", "end", "copy":
		return
	case "set", "reset":
		if s.banco == "" && v[1] != "client_encoding" && v[1] != "standard_conforming_strings" {
			k, n := s.chave("CONFIG", v[1:])
			if n > 0 {
				s.inserir(k, nil, true)
			}
		}
		return
	case "grant", "revoke", "comment":
		i := achar(v, "on")
		if i < 0 {
			i = 0
		}
		if i+1 >= len(v) {
			s.ignorar()
			return
		}
		fim := len(v)
		for _, palavra := range []string{"to", "from", "is"} {
			if j := achar(v, palavra); j > i {
				fim = min(fim, j)
			}
		}
		k := chaveSQL{s.banco, strings.ToUpper(v[0]), "", strings.Join(v[i+1:fim], " ")}
		s.inserir(k, v, true)
		return
	case "create", "alter":
	default:
		s.ignorar()
		return
	}
	resto := v[1:]
	if comeca(resto, "or", "replace") {
		resto = resto[2:]
	}
	for len(resto) > 0 && slices.Contains([]string{"unique", "unlogged", "temporary", "temp", "constraint"}, resto[0]) {
		resto = resto[1:]
	}
	if len(resto) < 2 {
		s.ignorar()
		return
	}
	tipo := strings.ToUpper(resto[0])
	resto = resto[1:]
	if tipo == "MATERIALIZED" && comeca(resto, "view") {
		tipo = "MATERIALIZED VIEW"
		resto = resto[1:]
	}
	switch tipo {
	case "DATABASE", "SCHEMA", "TABLE", "INDEX", "VIEW", "MATERIALIZED VIEW", "FUNCTION", "PROCEDURE", "TRIGGER", "SEQUENCE", "TYPE", "DOMAIN", "EXTENSION", "ROLE", "USER", "TABLESPACE":
	default:
		s.ignorar()
		return
	}
	if comeca(resto, "if", "not", "exists") {
		resto = resto[3:]
	}
	if comeca(resto, "only") || comeca(resto, "concurrently") {
		resto = resto[1:]
	}
	k, n := s.chave(tipo, resto)
	if n == 0 {
		s.ignorar()
		return
	}
	resto = resto[n:]
	if v[0] == "alter" {
		if tipo == "ROLE" || tipo == "USER" {
			s.inserir(chaveSQL{s.banco, "ALTER ROLE", "", k.nome}, nil, true)
			return
		}
		if j := achar(resto, "owner", "to"); j >= 0 && j+3 == len(resto) && identificador(resto[j+2]) {
			if i, ok := s.indice[k]; ok && i >= 0 {
				s.c.Objetos[i].Owner = resto[j+2]
			} else {
				s.ignorar()
			}
			return
		}
		if tipo == "TABLE" && comeca(resto, "add") {
			trecho := resto[1:]
			if comeca(trecho, "column") {
				trecho = trecho[1:]
			}
			s.componente(k, trecho)
			return
		}
		k.tipo = "ALTER " + tipo
		s.inserir(k, v, true)
		return
	}
	if tipo == "ROLE" || tipo == "USER" || tipo == "TABLESPACE" || tipo == "DATABASE" {
		s.inserir(k, nil, true)
		return
	}
	var refs []chaveSQL
	for j, p := range resto {
		alvo := ""
		switch {
		case (tipo == "INDEX" || tipo == "TRIGGER") && p == "on":
			alvo = "TABLE"
		case tipo == "TRIGGER" && (p == "function" || p == "procedure"):
			alvo = "FUNCTION"
		case (tipo == "VIEW" || tipo == "MATERIALIZED VIEW") && (p == "from" || p == "join"):
			alvo = "TABLE"
		}
		if alvo != "" && len(refs) < 64 {
			t, m := s.chave(alvo, resto[j+1:])
			if m > 0 {
				refs = append(refs, t)
			}
		}
	}
	i := s.inserir(k, v, tipo != "SCHEMA" && tipo != "EXTENSION", refs...)
	if i < 0 {
		return
	}
	if tipo == "EXTENSION" {
		s.c.Objetos[i].Observacao = "Extensão declarada. Disponibilidade não verificada."
	}
	if tipo == "TABLE" {
		if !comeca(resto, "(") {
			s.ignorar()
			return
		}
		nivel, inicio := 0, 1
		for j, x := range resto {
			if s.c.interrompido {
				return
			}
			switch x {
			case "(":
				nivel++
			case ")":
				nivel--
				if nivel == 0 {
					if inicio < j {
						s.componente(k, resto[inicio:j])
					}
					return
				}
			case ",":
				if nivel == 1 {
					s.componente(k, resto[inicio:j])
					inicio = j + 1
				}
			}
		}
		s.ignorar()
	}
}
func (s *leitorSQL) componente(t chaveSQL, v []string) {
	if len(v) < 2 {
		s.ignorar()
		return
	}
	chave := chaveSQL{t.banco, "COLUMN", t.esquema, t.nome + "." + v[0]}
	restricao := slices.Contains([]string{"constraint", "primary", "foreign", "check", "unique", "exclude"}, v[0])
	refs := []chaveSQL{t}
	if !restricao {
		if !identificador(v[0]) || !identificador(v[1]) {
			s.ignorar()
			return
		}
		fim := len(v)
		for j, p := range v[1:] {
			if slices.Contains([]string{"default", "constraint", "not", "null", "primary", "unique", "check", "references", "generated", "collate"}, p) {
				fim = j + 1
				break
			}
		}
		if i := s.inserir(chave, v, true, t); i >= 0 && fim > 1 && fim < 64 {
			tipo := strings.Join(v[1:fim], " ")
			if len(tipo) <= 256 {
				s.c.Objetos[i].TipoDado = tipo
			}
		}
		if achar(v, "primary", "key") < 0 && achar(v, "references") < 0 && achar(v, "unique") < 0 && achar(v, "check") < 0 {
			return
		}
		refs = append(refs, chave)
	}
	chave.tipo = "CONSTRAINT"
	if v[0] == "constraint" {
		chave.nome = t.nome + "." + v[1]
	} else {
		chave.nome = t.nome + " · " + strings.Join(v[:min(3, len(v))], " ")
	}
	if j := achar(v, "references"); j >= 0 {
		ref, n := s.chave("TABLE", v[j+1:])
		if n > 0 {
			refs = append(refs, ref)
			refs = append(refs, colunasDaChave(ref, v[j+1+n:])...)
		}
		if k := achar(v, "foreign", "key"); k >= 0 {
			refs = append(refs, colunasDaChave(t, v[k+2:])...)
		}
	}
	s.inserir(chave, v, true, refs...)
}
func colunasDaChave(t chaveSQL, v []string) []chaveSQL {
	var refs []chaveSQL
	if comeca(v, "(") {
		for _, n := range v[1:] {
			if n == ")" || len(refs) == 32 {
				break
			}
			if identificador(n) {
				refs = append(refs, chaveSQL{t.banco, "COLUMN", t.esquema, t.nome + "." + n})
			}
		}
	}
	return refs
}
