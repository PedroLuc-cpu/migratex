package desktop

import (
	"github.com/pedroluc-cpu/migratex/internal/api"
	"github.com/pedroluc-cpu/migratex/internal/studio"
	w "github.com/wailsapp/wails/v2/pkg/runtime"
	"path/filepath"
	"strings"
)

func (d *Servicos) ListaStudio() api.Resposta { return d.s.ListaStudio() }
func (d *Servicos) ImportarBackup(diretorio bool, solto string) api.Resposta {
	caminho := solto
	var erro error
	if solto != "" {
		if !filepath.IsAbs(solto) || strings.ContainsAny(solto, "\r\n\x00") || strings.HasPrefix(solto, `\\`) || !d.confirmar("Importar backup local", "Ler e validar este backup no Docker local?\n"+solto) {
			return api.Resposta{Codigo: 204}
		}
	} else if diretorio {
		caminho, erro = w.OpenDirectoryDialog(d.ctx, w.OpenDialogOptions{Title: "Selecionar pasta do pg_dump com toc.dat"})
	} else {
		caminho, erro = w.OpenFileDialog(d.ctx, w.OpenDialogOptions{Title: "Importar backup PostgreSQL", Filters: []w.FileFilter{{DisplayName: "PostgreSQL", Pattern: "*.sql;*.backup;*.dump;*.tar"}, {DisplayName: "Todos os arquivos", Pattern: "*"}}})
	}
	if erro != nil {
		return api.Resposta{Codigo: 400, Erro: "Não foi possível selecionar o backup"}
	}
	if caminho == "" {
		return api.Resposta{Codigo: 204}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx.Err() != nil {
		return api.Resposta{Erro: "Aplicativo em encerramento"}
	}
	return d.s.ImportarBackup(caminho)
}
func (d *Servicos) RestaurarBackup(id, confirmacao string) api.Resposta {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx.Err() != nil {
		return api.Resposta{Erro: "Aplicativo em encerramento"}
	}
	return d.s.RestaurarBackup(id, confirmacao)
}

func (d *Servicos) Inspecionar(id string, p studio.Pedido) api.Resposta {
	return d.s.Inspecionar(d.ctx, id, p)
}
