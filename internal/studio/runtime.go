package studio

import (
	"archive/zip"
	"context"
	"crypto/cipher"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type pacotePG struct{ Serie, Versao, Soma string }

func pacotesPG() []pacotePG {
	return []pacotePG{
		{"19", "19.0-4", "f46b3a4e94a932a3627e0ebc88935a13ed61cee9f6c476b6860635a76eb37e80"},
		{"18", "18.7-4", "c9bf7cec5fc3943bd89a3212db22d23394b1b14fa021432395bd1cbd05e77347"},
		{"17", "17.12-4", "a8cc32b7b87f849fe02f53a07a08f5f3fea1941bd607d347f1454e0502806a08"},
		{"9.3", "9.3.25-1", "ae3c527a33b5e4ec02a272d98e8ee3b7cbb4408fd0b27629bfa2d76a25d5dfa6"},
	}
}
func pacoteSerie(serie string) (pacotePG, bool) {
	for _, p := range pacotesPG() {
		if p.Serie == serie {
			return p, true
		}
	}
	return pacotePG{}, false
}
func (p pacotePG) arquivo() string { return "postgresql-" + p.Versao + "-windows-x64-binaries.zip" }

type chaveRuntime struct{}
type Gerente struct {
	raiz       string
	cofre      cipher.AEAD
	docker     atomic.Bool
	mu         sync.Mutex
	servidores map[string]*instancia
}

func ComRuntime(ctx context.Context, pasta string, cofre cipher.AEAD) context.Context {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return ctx
	}
	g := &Gerente{raiz: filepath.Join(pasta, "PostgreSQL"), cofre: cofre, servidores: make(map[string]*instancia)}
	_, e := os.Stat(filepath.Join(g.raiz, "docker"))
	g.docker.Store(e == nil)
	return context.WithValue(ctx, chaveRuntime{}, g)
}
func gerente(ctx context.Context) *Gerente { g, _ := ctx.Value(chaveRuntime{}).(*Gerente); return g }
func Nativo(ctx context.Context) bool      { g := gerente(ctx); return g != nil && !g.docker.Load() }
func SelecionarRuntime(ctx context.Context, docker bool) error {
	g := gerente(ctx)
	if g == nil {
		return errors.New("modo nativo disponível no Windows x64")
	}
	if os.MkdirAll(g.raiz, 0700) != nil {
		return errors.New("pasta de runtimes indisponível")
	}
	arq := filepath.Join(g.raiz, "docker")
	if docker {
		if os.WriteFile(arq, nil, 0600) != nil {
			return errors.New("não foi possível salvar preferência")
		}
	} else if e := os.Remove(arq); e != nil && !os.IsNotExist(e) {
		return errors.New("não foi possível salvar preferência")
	}
	g.docker.Store(docker)
	return nil
}
func (g *Gerente) pasta(p pacotePG) string { return filepath.Join(g.raiz, "runtimes", p.Versao) }
func (g *Gerente) instalado(p pacotePG) bool {
	b, e := os.ReadFile(filepath.Join(g.pasta(p), "sha256"))
	return e == nil && string(b) == p.Soma
}
func (g *Gerente) versoes() []Versao {
	var lista []Versao
	for _, p := range pacotesPG() {
		v := Versao{Serie: p.Serie, Suporte: "Windows x64 · " + p.Versao}
		if p.Serie == "9.3" {
			v.Suporte += " · Legado sem suporte"
		}
		if g.instalado(p) {
			v.Imagem = "Nativo " + p.Versao
		}
		lista = append(lista, v)
	}
	return lista
}

func InstalarRuntime(ctx context.Context, serie, caminho string, avisar func(string)) error {
	p, ok := pacoteSerie(serie)
	g := gerente(ctx)
	if !ok || g == nil {
		return errors.New("pacote indisponível para esta plataforma")
	}
	if g.instalado(p) {
		return nil
	}
	if os.MkdirAll(filepath.Dir(g.pasta(p)), 0700) != nil {
		return errors.New("diretório de runtimes indisponível")
	}
	tmp, e := os.MkdirTemp(filepath.Dir(g.pasta(p)), "instalar-")
	if e != nil {
		return errors.New("não foi possível preparar a instalação")
	}
	defer os.RemoveAll(tmp)
	ctx, cancelar := context.WithTimeout(ctx, 30*time.Minute)
	defer cancelar()
	if caminho == "" {
		exe, _ := os.Executable()
		local := filepath.Join(filepath.Dir(exe), p.arquivo())
		if _, e := os.Stat(local); e == nil {
			caminho = local
		}
	}
	var origem io.ReadCloser
	var total int64
	if caminho != "" {
		a, e := os.Open(caminho)
		if e != nil {
			return errors.New("ZIP indisponível")
		}
		defer a.Close()
		info, e := a.Stat()
		if e != nil || !info.Mode().IsRegular() {
			return errors.New("ZIP inválido")
		}
		origem = a
		total = info.Size()
	} else {
		avisar("Baixando " + p.arquivo() + " da EDB")
		req, _ := http.NewRequestWithContext(ctx, "GET", "https://get.enterprisedb.com/postgresql/"+p.arquivo(), nil)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			return errors.New("falha na conexão com a EDB. Importe o ZIP oficial")
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return errors.New("download indisponível. Importe o ZIP oficial")
		}
		origem = resp.Body
		total = resp.ContentLength
	}
	destino := filepath.Join(tmp, "pacote.zip")
	z, e := os.Create(destino)
	if e != nil {
		return errors.New("falha ao preparar o ZIP")
	}
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(z, h, &progresso{ctx: ctx, total: total, avisar: avisar}), io.LimitReader(origem, 600<<20))
	if errors.Join(e, z.Close()) != nil || n >= 600<<20 || fmt.Sprintf("%x", h.Sum(nil)) != p.Soma {
		return errors.New("ZIP inválido ou SHA-256 diferente do pacote esperado " + p.arquivo())
	}
	avisar("SHA-256 confirmado. Instalando binários, bibliotecas e recursos")
	pasta := filepath.Join(tmp, "pgsql")
	if e := extrairRuntime(ctx, destino, pasta); e != nil {
		return errors.New("não foi possível extrair o runtime. Confira o espaço disponível")
	}
	if serie == "9.3" {
		avisar("Verificando dependência Microsoft Visual C++ 2010 SP1 x64")
		if e := prepararVC(ctx, tmp, pasta, filepath.Dir(caminho)); e != nil {
			return e
		}
	}
	if _, e := verificarBinarios(ctx, pasta, p.Serie); e != nil {
		return e
	}
	if os.WriteFile(filepath.Join(pasta, "sha256"), []byte(p.Soma), 0600) != nil || !publicarRuntime(ctx, pasta, g.pasta(p)) {
		return errors.New("não foi possível publicar o runtime verificado")
	}
	avisar("Instalado PostgreSQL " + p.Versao)
	return nil
}
func extrairRuntime(ctx context.Context, arquivo, pasta string) error {
	z, e := zip.OpenReader(arquivo)
	if e != nil {
		return e
	}
	defer z.Close()
	var total uint64
	for _, item := range z.File {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		nome, ok := strings.CutPrefix(item.Name, "pgsql/")
		if !ok || item.FileInfo().IsDir() {
			continue
		}
		parte, _, _ := strings.Cut(nome, "/")
		if parte != "bin" && parte != "lib" && parte != "share" && !strings.HasSuffix(nome, ".txt") {
			continue
		}
		if !filepath.IsLocal(nome) || strings.ContainsAny(nome, ":\\") || !item.Mode().IsRegular() || item.UncompressedSize64 > 1<<30 || total+item.UncompressedSize64 > 2<<30 {
			return errors.New("entrada inválida")
		}
		total += item.UncompressedSize64
		caminho := filepath.Join(pasta, nome)
		if e = os.MkdirAll(filepath.Dir(caminho), 0700); e != nil {
			return e
		}
		r, e := item.Open()
		if e != nil {
			return e
		}
		f, e := os.OpenFile(caminho, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			r.Close()
			return e
		}
		_, e = io.Copy(f, r)
		if e = errors.Join(e, r.Close(), f.Close()); e != nil {
			return e
		}
	}
	return nil
}

// Lê apenas as bibliotecas do pacote da Microsoft. Não executa o instalador nem altera o sistema.
func prepararVC(ctx context.Context, tmp, pasta, origem string) error {
	var r io.ReadCloser
	if f, e := os.Open(filepath.Join(origem, "vcredist_x64.exe")); origem != "." && e == nil {
		r = f
	} else {
		if f != nil {
			f.Close()
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", "https://download.microsoft.com/download/1/6/5/165255e7-1014-4d0a-b094-b6a430a6bffc/vcredist_x64.exe", nil)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			return errors.New("obtenha o Visual C++ 2010 SP1 x64 da Microsoft e coloque vcredist_x64.exe junto ao ZIP")
		}
		r = resp.Body
	}
	defer r.Close()
	exe := filepath.Join(tmp, "vc.exe")
	f, e := os.Create(exe)
	if e != nil {
		return errors.New("falha ao preparar Visual C++")
	}
	h := sha256.New()
	_, e = io.Copy(io.MultiWriter(h, f), io.LimitReader(r, 20<<20))
	if errors.Join(e, f.Close()) != nil || fmt.Sprintf("%x", h.Sum(nil)) != "f3b7a76d84d23f91957aa18456a14b4e90609e4ce8194c5653384ed38dada6f3" {
		return errors.New("Visual C++ 2010 SP1 x64 não confere com o SHA-256 esperado")
	}
	extrair := func(arq, nome, destino string) error {
		c := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "tar.exe"), "-xOf", arq, nome)
		silencioso(c)
		f, e := os.Create(destino)
		if e != nil {
			return e
		}
		c.Stdout = f
		return errors.Join(c.Run(), f.Close())
	}
	cab := filepath.Join(tmp, "vc_red.cab")
	if extrair(exe, "vc_red.cab", cab) != nil {
		return errors.New("tar.exe do Windows não conseguiu extrair o pacote Microsoft")
	}
	for _, dll := range []string{"msvcr100", "msvcp100"} {
		nome := "F_CENTRAL_" + dll + "_x64"
		cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "expand.exe"), cab, "-F:"+nome, tmp)
		silencioso(cmd)
		if cmd.Run() != nil || os.Rename(filepath.Join(tmp, nome), filepath.Join(pasta, "bin", dll+".dll")) != nil {
			return errors.New("bibliotecas do Visual C++ indisponíveis")
		}
	}
	return nil
}

// O Windows pode manter um executável recém-verificado aberto por alguns instantes.
func publicarRuntime(ctx context.Context, tmp, destino string) bool {
	for tentativa := 0; tentativa < 30; tentativa++ {
		if os.Rename(tmp, destino) == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(200 * time.Millisecond):
		}
	}
	return false
}
