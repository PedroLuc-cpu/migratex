package studio

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"sort"
	"strings"
)

type Pagina struct {
	Linhas           [][]*string
	Cursor           []string
	Mais, Posicional bool
}

func montar(d Detalhes, p Pedido) (string, []any, bool, error) {
	invalido := errors.New("parâmetros da leitura inválidos")
	if p.Inicio < 0 || p.Inicio > 10000 || len(p.Filtros) > 12 || p.Limite < 1 || p.Limite > 100 {
		return "", nil, false, invalido
	}
	var args []any
	parametro := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	campos := []string{"ctid::text"}
	chaves := []Coluna{}
	nomes := map[string]Coluna{}
	citar := func(n string) string { return pgx.Identifier{n}.Sanitize() }
	for _, c := range d.Colunas {
		n := citar(c.Nome)
		switch {
		case !c.Legivel:
			campos = append(campos, "'[tipo protegido]'::text")
		case c.Tipo == "bytea":
			campos = append(campos, "'Binário · '||octet_length("+n+")||' bytes'")
		default:
			campos = append(campos, "left("+n+"::text,257)")
		}
		if c.Legivel {
			nomes[c.Nome] = c
		}
		if c.PK > 0 {
			chaves = append(chaves, c)
		}
	}
	tabela := " FROM ONLY " + pgx.Identifier{d.Esquema, d.Nome}.Sanitize()
	if p.Acao == "campo" {
		c, ok := nomes[p.Campo]
		if !ok || c.Tipo == "bytea" || len(p.Linha) > 32 {
			return "", nil, false, invalido
		}
		return "SELECT substring(" + citar(c.Nome) + "::text FROM " + parametro(p.Inicio*16384+1) + " FOR 16385)" + tabela + " WHERE ctid=" + parametro(p.Linha) + "::tid LIMIT 1", args, false, nil
	}
	cond := []string{"true"}
	for _, f := range p.Filtros {
		c, ok := nomes[f.Coluna]
		if !ok || len(f.Valor) > 4096 {
			return "", nil, false, invalido
		}
		n := citar(f.Coluna)
		switch f.Operador {
		case "IS NULL", "IS NOT NULL":
			cond = append(cond, n+" "+f.Operador)
		case "CONTAINS":
			if c.Tipo == "bytea" {
				return "", nil, false, invalido
			}
			cond = append(cond, "strpos(lower("+n+"::text),lower("+parametro(f.Valor)+"))>0")
		case "=", "<>", "<", ">", "<=", ">=":
			if c.Tipo == "bytea" {
				return "", nil, false, invalido
			}
			cond = append(cond, n+f.Operador+parametro(f.Valor))
		default:
			return "", nil, false, invalido
		}
	}
	sort.Slice(chaves, func(i, j int) bool { return chaves[i].PK < chaves[j].PK })
	pos := len(chaves) == 0
	ordem := []string{}
	if p.Ordem != "" {
		c, ok := nomes[p.Ordem]
		if !ok || c.Tipo == "bytea" {
			return "", nil, false, invalido
		}
		ordem = append(ordem, citar(c.Nome))
		pos = pos || c.Nulo
	}
	for _, c := range chaves {
		if !c.Legivel || c.Tipo == "bytea" {
			pos = true
			continue
		}
		if c.Nome != p.Ordem {
			ordem = append(ordem, citar(c.Nome))
		}
	}
	sentido, op := " ASC", ">"
	if p.Desc {
		sentido, op = " DESC", "<"
	}
	if pos {
		if len(p.Cursor) != 0 {
			return "", nil, false, invalido
		}
		ordem = append(ordem, "ctid")
	} else {
		if p.Inicio != 0 {
			return "", nil, false, invalido
		}
		for _, n := range ordem {
			campos = append(campos, "left("+n+"::text,4097)")
		}
		if len(p.Cursor) > 0 {
			if len(p.Cursor) != len(ordem) {
				return "", nil, false, invalido
			}
			marcadores := []string{}
			for _, v := range p.Cursor {
				if len(v) > 16384 {
					return "", nil, false, invalido
				}
				marcadores = append(marcadores, parametro(v))
			}
			cond = append(cond, "("+strings.Join(ordem, ",")+")"+op+"("+strings.Join(marcadores, ",")+")")
		}
	}
	sql := "SELECT " + strings.Join(campos, ",") + tabela + " WHERE " + strings.Join(cond, " AND ") + " ORDER BY " + strings.Join(ordem, sentido+",") + sentido + " LIMIT " + parametro(p.Limite+1)
	if pos {
		sql += " OFFSET " + parametro(p.Inicio)
	}
	return sql, args, pos, nil
}
func dados(ctx context.Context, tx pgx.Tx, d Detalhes, p Pedido) (any, error) {
	sql, args, pos, e := montar(d, p)
	if e != nil {
		return nil, e
	}
	args = append([]any{pgx.QueryExecModeExec}, args...)
	if p.Acao == "campo" {
		var texto *string
		e = tx.QueryRow(ctx, sql, args...).Scan(&texto)
		return texto, e
	}
	r, e := tx.Query(ctx, sql, args...)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	v := Pagina{Linhas: [][]*string{}, Posicional: pos}
	total := 0
	for r.Next() {
		if len(v.Linhas) == p.Limite {
			v.Mais = true
			break
		}
		linha := []*string{}
		v.Cursor = nil
		for i, b := range r.RawValues() {
			total += len(b)
			if total > 8<<20 {
				return nil, errors.New("reduza o tamanho da página")
			}
			if i > len(d.Colunas) {
				if len([]rune(string(b))) > 4096 {
					return nil, errors.New("chave extensa demais")
				}
				v.Cursor = append(v.Cursor, string(b))
			} else if b == nil {
				linha = append(linha, nil)
			} else {
				valor := string(b)
				linha = append(linha, &valor)
			}
		}
		v.Linhas = append(v.Linhas, linha)
	}
	return v, r.Err()
}
