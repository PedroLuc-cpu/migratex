package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/pedroluc-cpu/migratex/internal/catalogo"
	"strings"
)

func (s *Servidor) dados(ctx context.Context, p Pedido, op *Operacao, avisar func(string)) error {
	ca, sa, erro := s.buscar(p.Origem)
	if erro != nil {
		return erro
	}
	cb, sb, erro := s.buscar(p.Destino)
	if erro != nil {
		return erro
	}
	if p.EsquemaOrigem == "" || p.EsquemaDestino == "" {
		return errors.New("informe os schemas")
	}
	a, erro := pgx.Connect(ctx, ca.url(sa))
	if erro != nil {
		return errors.New("origem indisponível")
	}
	defer a.Close(ctx)
	b, erro := pgx.Connect(ctx, cb.url(sb))
	if erro != nil {
		return errors.New("destino indisponível")
	}
	defer b.Close(ctx)
	origem, erro := catalogo.Ler(ctx, a, p.EsquemaOrigem)
	if erro != nil {
		return errors.New("falha ao ler catálogo de origem")
	}
	destino, erro := catalogo.Ler(ctx, b, p.EsquemaDestino)
	if erro != nil {
		return errors.New("falha ao ler catálogo de destino")
	}
	lista := catalogo.Comparar(origem, destino)
	if p.Tipo == "transferir" {
		return catalogo.Transferir(ctx, a, b, p.EsquemaOrigem, p.EsquemaDestino, p.Tabelas, lista, avisar)
	}
	passos := []string{}
	for _, item := range lista {
		passos = append(passos, item.Passos...)
	}
	dados, _ := json.Marshal([]any{ca.ID, cb.ID, p.EsquemaOrigem, p.EsquemaDestino, passos})
	assinatura := fmt.Sprintf("%x", sha256.Sum256(dados))
	if p.Tipo == "comparar" {
		// O relatório persiste apenas assinaturas de código e não guarda literais SQL.
		for _, diff := range lista {
			for _, obj := range []*catalogo.Objeto{diff.Origem, diff.Destino} {
				if obj == nil {
					continue
				}
				obj.Comentario = ""
				obj.Dependencias = nil
				if obj.Definicao != "" {
					obj.Definicao = fmt.Sprintf("SHA-256 %x", sha256.Sum256([]byte(obj.Definicao)))
				}
				for _, campos := range [][]string{obj.Colunas, obj.Indices, obj.Restricoes} {
					for i, valor := range campos {
						if strings.Contains(valor, "'") {
							campos[i] = fmt.Sprintf("Expressão SQL · SHA-256 %x", sha256.Sum256([]byte(valor)))
						}
					}
				}
			}
		}

		op.Resultado = map[string]any{"Objetos": lista, "Assinatura": assinatura, "Passos": passos}
		return nil
	}
	if p.Plano != assinatura || len(passos) == 0 {
		return errors.New("refaça a comparação e revise os passos")
	}
	tx, erro := b.Begin(ctx)
	if erro != nil {
		return errors.New("falha ao iniciar alteração")
	}
	defer tx.Rollback(ctx)
	if _, erro = tx.Exec(ctx, "SET LOCAL search_path=pg_catalog;SET LOCAL lock_timeout='5s'"); erro != nil {
		return errors.New("falha ao proteger sessão")
	}
	for _, sql := range passos {
		avisar(sql)
		if _, erro = tx.Exec(ctx, sql); erro != nil {
			return errors.New("falha ao adicionar coluna")
		}
	}
	if tx.Commit(ctx) != nil {
		return errors.New("confira a confirmação no destino")
	}
	return nil
}
