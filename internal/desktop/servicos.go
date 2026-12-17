package desktop

import (
	"context"
	"fmt"
	"github.com/pedroluc-cpu/migratex/internal/api"
	w "github.com/wailsapp/wails/v2/pkg/runtime"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const Versao = "0.1.0"

type Servicos struct {
	pronto chan struct{}
	ctx    context.Context
	pasta  string
	s      *api.Servidor
	log    *slog.Logger
	mu     sync.Mutex
}

func (d *Servicos) Pronto() bool                 { <-d.pronto; return d.s != nil }
func (d *Servicos) ListarConexoes() api.Resposta { return d.s.Conexoes() }
func (d *Servicos) GravarConexao(id string, entrada api.EntradaConexao) api.Resposta {
	return d.s.GravarConexao(id, entrada)
}
func (d *Servicos) ExcluirConexao(id, nome string) api.Resposta { return d.s.ExcluirConexao(id, nome) }
func (d *Servicos) TestarConexao(id string) api.Resposta        { return d.s.TestarConexao(d.ctx, id) }
func (d *Servicos) Catalogo(id, esquema string) api.Resposta    { return d.s.Catalogo(d.ctx, id, esquema) }
func (d *Servicos) Dados(id, esquema, tabela string, pagina int) api.Resposta {
	ctx, fim := context.WithTimeout(d.ctx, 20*time.Second)
	defer fim()
	return d.s.Pagina(ctx, id, esquema, tabela, pagina)
}
func (d *Servicos) Migracoes(id string) api.Resposta { return d.s.Migracoes(d.ctx, id, true) }
func (d *Servicos) CriarMigracao(nome string) api.Resposta {
	return d.s.CriarMigracao(api.NovaMigracao{Nome: nome})
}
func (d *Servicos) Resumo() api.Resposta            { return d.s.Resumo() }
func (d *Servicos) Auditoria() api.Resposta         { return d.s.Auditoria() }
func (d *Servicos) Atualizacoes() api.Resposta      { return d.s.Atualizacoes() }
func (d *Servicos) Operacoes() api.Resposta         { return d.s.Operacoes() }
func (d *Servicos) Operacao(id string) api.Resposta { return d.s.Detalhe(id) }
func (d *Servicos) Cancelar(id string) api.Resposta { return d.s.Cancelar(id) }
func (d *Servicos) Iniciar(p api.Pedido) api.Resposta {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx.Err() != nil {
		return api.Resposta{Erro: "Aplicativo em encerramento"}
	}
	return d.s.Iniciar(p)
}

type Ambiente struct{ Projeto, Pasta, Versao, Ferramentas string }

func (d *Servicos) Ambiente() Ambiente {
	return Ambiente{d.s.Projeto(), d.pasta, Versao, d.s.Ferramentas()}
}
func (d *Servicos) SelecionarProjeto() (string, error) {
	pasta, erro := w.OpenDirectoryDialog(d.ctx, w.OpenDialogOptions{Title: "Selecionar projeto de migrations confiável"})
	if erro != nil || pasta == "" {
		return "", erro
	}
	if !d.confirmar("Selecionar projeto", "Usar o projeto "+pasta+"? Autorize apenas projetos confiáveis. O aplicativo criará migratex.yaml e a pasta de migrations se necessário. O arquivo upgrade.yaml pode indicar executáveis locais.") {
		return "", nil
	}
	if erro = prepararProjeto(pasta); erro != nil {
		return "", erro
	}
	if !d.s.SelecionarProjeto(pasta) {
		return "", fmt.Errorf("aguarde a operação atual")
	}
	return pasta, os.WriteFile(filepath.Join(d.pasta, "projeto.txt"), []byte(pasta), 0600)
}
func (d *Servicos) confirmar(titulo, texto string) bool {
	sim, nao := "Sim", "Não"
	// No Windows o Wails interpreta identificadores fixos e o sistema traduz os botões.
	if runtime.GOOS == "windows" {
		sim, nao = "Yes", "No"
	}
	escolha, erro := w.MessageDialog(d.ctx, w.MessageDialogOptions{Title: titulo, Type: w.QuestionDialog, Message: texto, Buttons: []string{sim, nao}, DefaultButton: nao, CancelButton: nao})
	return erro == nil && escolha == sim
}
func (d *Servicos) Copiar(texto string) error { return w.ClipboardSetText(d.ctx, texto) }
func (d *Servicos) AbrirPasta(tipo string) error {
	pasta := d.pasta
	switch tipo {
	case "projeto":
		pasta = d.s.Projeto()
	case "backups":
		pasta = filepath.Join(d.pasta, "Backups")
	case "logs":
		pasta = filepath.Join(d.pasta, "Logs")
	default:
		return fmt.Errorf("diretório inválido")
	}
	if erro := os.MkdirAll(pasta, 0700); erro != nil {
		return erro
	}
	return abrirPasta(pasta)
}
func (d *Servicos) Exportar(nome, texto string) (bool, error) {
	ext := filepath.Ext(nome)
	if ext != ".md" && ext != ".json" && ext != ".csv" || filepath.Base(nome) != nome || strings.ContainsAny(nome, ":/\\") {
		return false, fmt.Errorf("nome de relatório inválido")
	}
	arquivo, erro := w.SaveFileDialog(d.ctx, w.SaveDialogOptions{Title: "Salvar relatório", DefaultFilename: nome, Filters: []w.FileFilter{{DisplayName: "Relatório", Pattern: "*" + ext}}})
	if arquivo == "" || erro != nil {
		return false, erro
	}
	if filepath.Ext(arquivo) != ext {
		return false, fmt.Errorf("use a extensão %s", ext)
	}
	if erro = novoArquivo(arquivo, []byte(texto)); erro != nil {
		return false, fmt.Errorf("escolha um novo nome em uma pasta gravável")
	}
	return true, nil
}
func (d *Servicos) Backup() (string, error) {
	dir := filepath.Join(d.pasta, "Backups")
	if erro := os.MkdirAll(dir, 0700); erro != nil {
		return "", erro
	}
	destino := filepath.Join(dir, time.Now().Format("20060102-150405")+".mxb")
	if erro := salvarBackup(d.s, d.pasta, destino); erro != nil {
		return "", erro
	}
	return destino, nil
}
func (d *Servicos) Restaurar() (bool, error) {
	if d.s.Ocupado() {
		return false, fmt.Errorf("aguarde a operação em curso")
	}
	arquivo, erro := w.OpenFileDialog(d.ctx, w.OpenDialogOptions{Title: "Restaurar base administrativa", Filters: []w.FileFilter{{DisplayName: "MigrateX", Pattern: "*.mxb"}}})
	if erro != nil || arquivo == "" {
		return false, erro
	}
	segredo, erro := chave(d.pasta)
	if erro != nil {
		return false, erro
	}
	if _, erro = validarBackup(arquivo, segredo); erro != nil {
		return false, erro
	}
	if !d.confirmar("Restaurar base administrativa", "Substituir conexões e histórico local ao reiniciar? A base anterior será mantida. Os bancos externos não serão modificados.") {
		return false, nil
	}
	dados, erro := lerLimitado(arquivo)
	if erro != nil {
		return false, erro
	}
	if erro = novoArquivo(filepath.Join(d.pasta, "restaurar.mxb"), dados); erro != nil {
		return false, erro
	}
	return true, nil
}
func (d *Servicos) notificar(op api.Operacao) {
	evento := "OperationProgress"
	switch op.Estado {
	case "Pending":
		evento = "OperationStarted"
	case "Completed":
		evento = "OperationCompleted"
	case "CompletedWithWarnings":
		evento = "OperationWarning"
	case "Cancelled":
		evento = "OperationCancelled"
	case "Failed", "RecoveryRequired":
		evento = "OperationFailed"
	}
	d.log.Info("operação", "id", op.ID, "tipo", op.Tipo, "estado", op.Estado, "eventos", len(op.Eventos))
	op.Resultado = nil
	w.EventsEmit(d.ctx, evento, op)
	if len(op.Eventos) > 0 {
		w.EventsEmit(d.ctx, "OperationLog", op.ID, op.Eventos[len(op.Eventos)-1])
	}
	if op.Fim != nil && w.IsNotificationAvailable(d.ctx) {
		if erro := w.SendNotification(d.ctx, w.NotificationOptions{ID: op.ID, Title: "MigrateX · " + op.Tipo, Body: op.Estado}); erro != nil {
			d.log.Warn("notificação indisponível")
		}
	}
}

func (d *Servicos) SelecionarFerramentas() (string, error) {
	pasta, erro := w.OpenDirectoryDialog(d.ctx, w.OpenDialogOptions{Title: "Escolher bin do PostgreSQL de destino"})
	if erro != nil || pasta == "" {
		return "", erro
	}
	real, erro := filepath.EvalSymlinks(pasta)
	if erro != nil || real != pasta || !filepath.IsAbs(pasta) {
		return "", fmt.Errorf("selecione um diretório local sem links")
	}
	for _, nome := range []string{"pg_dump", "pg_restore"} {
		if runtime.GOOS == "windows" {
			nome += ".exe"
		}
		info, e := os.Lstat(filepath.Join(pasta, nome))
		if e != nil || !info.Mode().IsRegular() {
			return "", fmt.Errorf("ferramenta ausente: %s", nome)
		}
	}
	if !d.confirmar("Autorizar ferramentas PostgreSQL", "Confiar nas ferramentas PostgreSQL em "+pasta+"? Esses programas serão executados pela sua conta.") {
		return "", nil
	}
	if d.s.Ocupado() {
		return "", fmt.Errorf("aguarde a operação atual")
	}
	return pasta, os.WriteFile(filepath.Join(d.pasta, "postgres-bin.txt"), []byte(pasta), 0600)
}
