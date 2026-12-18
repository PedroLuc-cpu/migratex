package studio

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
)

func (c *coletor) arquivoFisico(ctx context.Context, f fonte, b Backup) error {
	soma, e := f.copiar(ctx, io.Discard, c.avisar)
	if e != nil || soma != b.SHA256 {
		return errors.New("assinatura física divergente ou cópia incompleta")
	}
	c.Fisico = map[string]string{"Versão principal": f.Versao, "Integridade": "Estrutura preliminar"}
	for _, nome := range []string{"PG_VERSION", "global", "base", "pg_wal", "pg_xlog", "pg_tblspc", "backup_label", "tablespace_map", "backup_manifest"} {
		if f.fisico.presentes[nome] {
			c.adicionar(Entrada{Tipo: "ARQUIVO/DIRETÓRIO", Nome: nome})
		}
	}
	if !f.fisico.wal {
		c.alerta("Aviso", "Nenhum segmento WAL local identificado. Verifique o arquivo externo de WAL.")
	}
	c.alerta("RequiresRestore", "O catálogo lógico, os nomes dos bancos e a recuperabilidade do cluster não foram confirmados.")
	if f.Versao != "18" || f.Formato != "PGDATA" {
		c.alerta("Aviso", "Verificação oficial limitada a diretórios PGDATA 18. Nenhum binário incompatível foi usado.")
		return nil
	}
	if Nativo(ctx) {
		c.alerta("Aviso", "Inspeção física adicional exige o modo Docker")
		return nil
	}
	e = isolar(ctx, f.Bytes, func(a ambiente) error {
		if e := c.versao(ctx, a, "pg_controldata"); e != nil {
			return e
		}
		c.avisar("Conferindo cópia física em isolamento, sem iniciar o servidor")
		assinatura, e := a.enviar(ctx, f, c.avisar)
		if e != nil || assinatura != b.SHA256 {
			return errors.New("cópia física não confirmada")
		}
		dados, e := c.ferramenta(ctx, a, "pg_controldata", 16384, copia)
		if e != nil {
			return e
		}
		for linha := range strings.SplitSeq(dados, "\n") {
			chave, v, _ := strings.Cut(linha, ":")
			if rotulo := map[string]string{"Database system identifier": "Identificador do sistema", "Database cluster state": "Estado registrado", "Database block size": "Bytes por bloco", "Bytes per WAL segment": "Bytes por segmento WAL"}[chave]; rotulo != "" {
				c.Fisico[rotulo] = strings.TrimSpace(v)
			}
		}
		if f.fisico.presentes["backup_label"] {
			r, e := a.executar(ctx, "head", "-c", "4096", copia+"/backup_label")
			if e == nil {
				if v := regexp.MustCompile(`(?m)^START WAL LOCATION: ([A-F0-9]+/[A-F0-9]+)`).FindSubmatch(r); len(v) > 1 {
					c.Fisico["LSN inicial"] = string(v[1])
				}
			}
		}
		if !f.fisico.presentes["backup_manifest"] {
			c.alerta("Aviso", "Sem manifesto para conferir com pg_verifybackup.")
			return nil
		}
		if e = c.versao(ctx, a, "pg_verifybackup"); e != nil {
			return e
		}
		if _, e = c.ferramenta(ctx, a, "pg_verifybackup", 4096, "--exit-on-error", copia); e != nil {
			c.Fisico["Integridade"] = "Falha na verificação oficial"
			c.alerta("Erro", "pg_verifybackup falhou. Confira manifesto, conteúdo e WAL antes de usar a cópia.")
			return nil
		}
		c.Fisico["Integridade"] = "Verificada por pg_verifybackup"
		return nil
	})
	if e != nil {
		c.alerta("Aviso", "Verificação oficial incompleta. Confira Docker, postgres:18-bookworm, assinatura e espaço disponível.")
	}
	return ctx.Err()
}
