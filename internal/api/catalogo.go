package api

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/pedroluc-cpu/migratex/internal/catalogo"

	"time"
)

func (s *Servidor) Catalogo(contexto context.Context, codigo, esquema string) Resposta {
	c, senha, erro := s.buscar(codigo)
	if erro != nil {
		return recusar(404, "Perfil não encontrado")
	}
	ctx, fim := context.WithTimeout(contexto, 20*time.Second)
	defer fim()
	b, erro := pgx.Connect(ctx, c.url(senha))
	if erro != nil {
		return recusar(502, "Falha ao conectar")
	}
	defer b.Close(ctx)
	lista, erro := catalogo.Ler(ctx, b, esquema)
	if erro != nil {
		return recusar(422, "Catálogo indisponível. Verifique acesso e tamanho do schema.")
	}
	return sucesso(lista)
}
