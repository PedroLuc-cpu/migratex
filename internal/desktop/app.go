//go:build windows || (linux && desktop)

package desktop

import (
	"context"
	"fmt"
	"github.com/pedroluc-cpu/migratex/internal/studio"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	w "github.com/wailsapp/wails/v2/pkg/runtime"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
)

func Executar(arquivos fs.FS) error {
	d := &Servicos{pronto: make(chan struct{})}
	var cancelar context.CancelFunc
	var arquivo *os.File
	iniciar := func(ctx context.Context) {
		defer close(d.pronto)
		var erro error
		d.ctx, cancelar = context.WithCancel(ctx)
		d.pasta, erro = diretorio()
		if erro == nil {
			erro = os.MkdirAll(filepath.Join(d.pasta, "Logs"), 0700)
		}
		if erro == nil {
			arquivo, erro = os.OpenFile(filepath.Join(d.pasta, "Logs", "desktop.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		}
		if erro == nil {
			d.log = slog.New(slog.NewJSONHandler(arquivo, nil))
			var segredo string
			segredo, erro = chave(d.pasta)
			if erro == nil {
				cifra, e := cofre(segredo)
				erro = e
				if erro == nil {
					d.ctx = studio.ComRuntime(d.ctx, d.pasta, cifra)
					d.s, erro = abrir(d.ctx, d.pasta)
				}
			}
		}
		if erro != nil {
			w.MessageDialog(ctx, w.MessageDialogOptions{Type: w.ErrorDialog, Title: "MigrateX", Message: fmt.Sprintf("Falha ao abrir dados locais. Preserve a pasta %s. %v", d.pasta, erro)})
			w.Quit(ctx)
			return
		}
		d.s.Notificar = d.notificar
		if w.InitializeNotifications(ctx) != nil {
			d.log.Warn("notificações indisponíveis")
		}
		d.log.Info("iniciado", "versao", Versao)
	}
	return wails.Run(&options.App{Title: "MigrateX Desktop", OnDomReady: aoCarregar, Width: 1360, Height: 860, MinWidth: 860, MinHeight: 620,
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: instancia, OnSecondInstanceLaunch: func(options.SecondInstanceData) {
			<-d.pronto
			if d.ctx != nil {
				w.WindowUnminimise(d.ctx)
				w.WindowShow(d.ctx)
			}
		}},
		AssetServer: &assetserver.Options{Assets: arquivos}, Bind: []interface{}{d}, OnStartup: iniciar,
		OnBeforeClose: func(ctx context.Context) bool {
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.s != nil && d.s.Ocupado() {
				w.MessageDialog(ctx, w.MessageDialogOptions{Type: w.WarningDialog, Title: "Operação em andamento", Message: "Aguarde a conclusão ou solicite o cancelamento em Operações, quando disponível."})
				return true
			}
			if cancelar != nil {
				cancelar()
			}
			return false
		},
		OnShutdown: func(ctx context.Context) {
			if cancelar != nil {
				cancelar()
			}
			if d.s != nil {
				if d.s.Fechar() != nil {
					d.log.Error("erro ao fechar base local")
				}
				studio.EncerrarRuntime(d.ctx)
				w.CleanupNotifications(ctx)
				d.log.Info("encerrado")
			}
			if arquivo != nil {
				arquivo.Close()
			}
		}})
}
