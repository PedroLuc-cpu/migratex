package desktop

import (
	"github.com/pedroluc-cpu/migratex/internal/api"
	"github.com/pedroluc-cpu/migratex/internal/studio"
	w "github.com/wailsapp/wails/v2/pkg/runtime"
	"path/filepath"
	"runtime"
	"strings"
)

func (d *Servicos) ListaStudio() api.Resposta { return d.s.ListaStudio() }
func (d *Servicos) ImportarBackup(diretorio bool, solto string) api.Resposta {
	caminho := solto
	var erro error
	if solto != "" {
		if !filepath.IsAbs(solto) || strings.ContainsAny(solto, "\r\n\x00") || strings.HasPrefix(solto, `\\`) || !d.confirmar("Importar backup local", "Importar este backup para verificação local?\n"+solto) {
			return api.Resposta{Codigo: 204}
		}
	} else if diretorio {
		caminho, erro = w.OpenDirectoryDialog(d.ctx, w.OpenDialogOptions{Title: "Selecionar diretório do pg_dump ou cópia física offline (PGDATA)"})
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

func (d *Servicos) AnalisarBackup(id string, limites studio.Limites) api.Resposta {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx.Err() != nil {
		return api.Resposta{Codigo: 409, Erro: "Aplicativo em encerramento"}
	}
	return d.s.AnalisarBackup(id, limites)
}
func (d *Servicos) InventarioBackup(id string) api.Resposta { return d.s.InventarioBackup(id) }

func (d *Servicos) VersoesPostgres() api.Resposta {
	lista, e := studio.Versoes(d.ctx)
	if e != nil {
		return api.Resposta{Codigo: 503, Erro: e.Error()}
	}
	return api.Resposta{Codigo: 200, Valor: lista}
}
func (d *Servicos) PrepararAmbiente(id, papel, serie, confirmacao string) api.Resposta {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx.Err() != nil {
		return api.Resposta{Codigo: 409, Erro: "Aplicativo em encerramento"}
	}
	return d.s.PrepararAmbiente(id, papel, serie, confirmacao)
}

func (d *Servicos) CompararAmbientes(id string) api.Resposta {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx.Err() != nil {
		return api.Resposta{Codigo: 409, Erro: "Aplicativo em encerramento"}
	}
	return d.s.CompararAmbientes(id)
}
func (d *Servicos) RiscosBackup(id string) api.Resposta { return d.s.RiscosBackup(id) }

func (d *Servicos) EscolherEstrategia(id, codigo string) api.Resposta {
	return d.s.EscolherEstrategia(d.ctx, id, codigo)
}

func (d *Servicos) PlanejarBackup(relatorio, plano, confirmacao string) api.Resposta {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx.Err() != nil {
		return api.Resposta{Codigo: 409, Erro: "Aplicativo em encerramento"}
	}
	return d.s.PlanejarBackup(relatorio, plano, confirmacao)
}
func (d *Servicos) PlanoBackup(id string) api.Resposta { return d.s.PlanoBackup(id) }

func (d *Servicos) ExecutarBackup(id, confirmacao string) api.Resposta {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx.Err() != nil {
		return api.Resposta{Codigo: 409, Erro: "Aplicativo em encerramento"}
	}
	return d.s.ExecutarBackup(id, confirmacao)
}

func (d *Servicos) RelatorioFinal(id string) api.Resposta { return d.s.RelatorioFinal(id) }
func (d *Servicos) ValidarBackup(id string, exportar bool) api.Resposta {
	var caminho string
	if exportar {
		var e error
		caminho, e = w.SaveFileDialog(d.ctx, w.SaveDialogOptions{Title: "Exportar banco atualizado em arquivo novo", DefaultFilename: "atualizado.dump", Filters: []w.FileFilter{{DisplayName: "PostgreSQL Custom", Pattern: "*.dump"}}})
		if e != nil {
			return api.Resposta{Codigo: 500, Erro: "Falha ao selecionar destino"}
		}
		if caminho == "" {
			return api.Resposta{Codigo: 200}
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx.Err() != nil {
		return api.Resposta{Codigo: 409, Erro: "Aplicativo em encerramento"}
	}
	return d.s.ValidarBackup(id, caminho)
}

func (d *Servicos) Runtimes() api.Resposta {
	return api.Resposta{Codigo: 200, Valor: map[string]bool{"Disponivel": runtime.GOOS == "windows" && runtime.GOARCH == "amd64", "Nativo": studio.Nativo(d.ctx)}}
}
func (d *Servicos) ModoPostgres(docker bool) api.Resposta { return d.s.ModoPostgres(docker) }
func (d *Servicos) InstalarPostgres(serie string, zip bool) api.Resposta {
	var arq string
	if zip {
		var e error
		arq, e = w.OpenFileDialog(d.ctx, w.OpenDialogOptions{Title: "Pacote oficial do PostgreSQL · Windows x64", Filters: []w.FileFilter{{DisplayName: "Binários EDB", Pattern: "*.zip"}}})
		if e != nil {
			return api.Resposta{Codigo: 400, Erro: "Arquivo indisponível"}
		}
		if arq == "" {
			return api.Resposta{Codigo: 200}
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx.Err() != nil {
		return api.Resposta{Codigo: 409, Erro: "Aplicativo em encerramento"}
	}
	return d.s.InstalarPostgres(serie, arq)
}
