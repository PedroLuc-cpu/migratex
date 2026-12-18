package studio

import (
	"context"
	"errors"
	"fmt"
	"strings"

	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
)

type Alternativa struct {
	Codigo, Titulo, Motivo string
	Elegivel               bool
}
type Recomendacao struct {
	Correcao                                      *CorrecaoOids
	Formato, Origem, Destino, Automatica, Escolha string
	Alternativas                                  []Alternativa
	Pendencias                                    []string
}

func (r Recomendacao) Selecionar(codigo string) error {
	if r.Automatica != "" {
		for _, op := range r.Alternativas {
			if op.Elegivel && (codigo == op.Codigo || codigo == "auto" && op.Codigo == r.Automatica) {
				return nil
			}
		}
	}
	return errors.New("estratégia indisponível para estas evidências")
}

type ferramentas struct{ psql, restaurar, exportar, fisica bool }

// Consulta apenas versões dos executáveis dentro dos contêineres retidos.
func (par ParAmbientes) ferramentas(ctx context.Context, fisico bool) (ferramentas, error) {
	var f ferramentas
	o, ativo, e := par.Origem.localizar(ctx)
	if e != nil || !ativo {
		return f, errors.New("origem indisponível")
	}
	d, ativo, e := par.Destino.localizar(ctx)
	if e != nil || !ativo {
		return f, errors.New("destino indisponível")
	}
	if (o.local == nil) != (d.local == nil) {
		return f, errors.New("prepare origem e destino no mesmo modo")
	}
	conferir := func(a ambiente, versao string, nomes ...string) bool {
		for _, nome := range nomes {
			saida, e := a.executar(ctx, nome, "--version")
			campos := strings.Fields(string(saida))
			if e != nil || len(campos) < 3 || campos[0] != nome || campos[1] != "(PostgreSQL)" || campos[2] != versao {
				return false
			}
		}
		return true
	}
	f.psql = conferir(d, par.VersaoDestino, "psql")
	f.restaurar = conferir(d, par.VersaoDestino, "pg_restore")
	f.exportar = conferir(o, par.VersaoOrigem, "pg_dump")
	if fisico {
		f.fisica = conferir(o, par.VersaoOrigem, "postgres", "pg_ctl", "pg_controldata") && conferir(d, par.VersaoDestino, "postgres", "pg_ctl", "pg_controldata", "pg_upgrade")
	}
	return f, ctx.Err()
}

func resolver(b Backup, o, d perfil, r RelatorioRiscos, f ferramentas) Recomendacao {
	rec := Recomendacao{Formato: b.Formato, Origem: o.Versao, Destino: d.Versao, Alternativas: []Alternativa{}, Pendencias: []string{}}
	bloqueado := false
	impedir := func(msg string) { bloqueado = true; rec.Pendencias = append(rec.Pendencias, msg) }
	if d.Numero/10000 <= o.Numero/10000 || o.Numero < 90200 || d.Numero < 170000 || d.Numero >= 200000 {
		impedir("Par de versões fora da matriz verificada. Use destino superior entre 17 e 19.")
	}
	if len(r.Verificacoes) == 0 || r.Estado == string(u.Incompativel) {
		impedir("Resolva os impedimentos do relatório antes de escolher uma estratégia.")
	}
	for _, v := range r.Verificacoes {
		switch v.Resultado {
		case u.Compativel, u.Aviso:
		case u.Manual:
			rec.Pendencias = append(rec.Pendencias, "Revisar "+v.Item)
		default:
			impedir(v.Item + " · " + v.Detalhe)
		}
	}
	adicionar := func(codigo, nome string, ok bool, motivo, falha string) {
		if !ok {
			motivo = falha
		}
		if bloqueado && ok {
			motivo = "Bloqueada pelo diagnóstico. " + motivo
		}
		rec.Alternativas = append(rec.Alternativas, Alternativa{codigo, nome, motivo, ok && !bloqueado})
		if ok && !bloqueado && rec.Automatica == "" {
			rec.Automatica = codigo
		}
	}
	switch b.Formato {
	case "PGDATA":
		if o.Bancos != 1 {
			impedir("A inspeção do banco postgres não cobre os demais bancos do cluster.")
		}
		mesmaConfig := o.Encoding == d.Encoding && o.Collation == d.Collation && o.Ctype == d.Ctype
		adicionar("physical", "Atualização física · pg_upgrade", f.fisica && mesmaConfig && o.Espacos == 0,
			"Cluster físico recuperado e binários individuais identificados. Modo cópia para preservar a origem.",
			"Confira pg_upgrade e ferramentas de cluster, locale, encoding e tablespaces.")
		if rec.Automatica == "physical" {
			rec.Pendencias = append(rec.Pendencias, fmt.Sprintf("Confirmar acesso conjunto aos dois volumes e binários, plataforma, bibliotecas, espaço e pg_upgrade --check. Matriz https://www.postgresql.org/docs/%d/pgupgrade.html", d.Numero/10000))
		}
	case "SQL":
		adicionar("plain", "Restauração lógica · psql", f.psql, "O arquivo contém um script SQL individual. Revise a sintaxe legada antes de reutilizá-lo.", "psql do destino ausente ou com versão divergente.")
	case "custom", "tar", "directory":
		adicionar("archive", "Restauração lógica · pg_restore", f.restaurar, "O arquivo lógico contém catálogo. A leitura pelo pg_restore do destino ainda precisa ser validada.", "pg_restore do destino ausente ou com versão divergente.")
	default:
		impedir("Formato sem restauração individual validada no Studio.")
		return rec
	}
	adicionar("redump", "Reexportação lógica · pg_dump e pg_restore", f.exportar && f.restaurar,
		"Usa o banco restaurado. Confira objetos globais, permissões e diferenças introduzidas ao restaurar a cópia.", "pg_dump da origem ou pg_restore do destino ausente ou divergente.")
	if len(o.Oids) > 0 && d.Numero >= 120000 && b.Formato != "PGDATA" {
		rec.Correcao = &CorrecaoOids{Tabelas: o.Oids, Dependencias: o.Dependencias, Indicios: o.Indicios}
		if podePreparar(b, o, d, r, f) {
			rec.Automatica = "preparar-oids"
			rec.Pendencias = []string{"Somente por cópia descartável e após confirmação de que os OIDs não são usados."}
			for _, v := range r.Verificacoes {
				if v.Resultado == u.Manual {
					rec.Pendencias = append(rec.Pendencias, "Revisar "+v.Item)
				}
			}
			rec.Alternativas = append(rec.Alternativas, Alternativa{"preparar-oids", "Preparação sem OIDs e reexportação lógica", "Exige ensaio em dois ambientes temporários. A origem permanece intacta.", true})
		}
	}
	return rec
}
