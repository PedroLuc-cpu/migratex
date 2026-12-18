package studio

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type credencial struct{ Serie, Senha, Leitor string }
type instancia struct {
	credencial
	base, bin, porta string
	fechar           func()
}

func (n *instancia) dados() string { return filepath.Join(n.base, "analise") }
func (n *instancia) comando(ctx context.Context, nome string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, filepath.Join(n.bin, nome+".exe"), args...)
	c.Dir = n.bin
	c.Env = []string{"PATH=" + n.bin + ";" + os.Getenv("SystemRoot") + "\\System32", "LC_ALL=C", "PGCLIENTENCODING=UTF8", "PGCONNECT_TIMEOUT=4"}
	for _, k := range []string{"SystemRoot", "WINDIR", "TEMP", "TMP", "ComSpec", "APPDATA", "USERPROFILE", "SystemDrive"} {
		if v := os.Getenv(k); v != "" {
			c.Env = append(c.Env, k+"="+v)
		}
	}
	if n.porta != "" && nome != "postgres" && nome != "initdb" && nome != "pg_ctl" {
		c.Env = append(c.Env, "PGHOST=127.0.0.1", "PGPORT="+n.porta, "PGUSER=mx_local", "PGPASSWORD="+n.Senha)
	}
	silencioso(c)
	c.WaitDelay = 3 * time.Second
	return c
}
func verificarBinarios(ctx context.Context, pasta, serie string) (string, error) {
	n := instancia{bin: filepath.Join(pasta, "bin")}
	p, _ := pacoteSerie(serie)
	versao, _, _ := strings.Cut(p.Versao, "-")
	for _, nome := range []string{"postgres", "initdb", "pg_ctl", "psql", "pg_restore", "pg_dump", "pg_isready", "createdb", "vacuumdb"} {
		b, e := n.comando(ctx, nome, "--version").Output()
		partes := strings.Fields(string(b))
		if e != nil || len(partes) < 3 || partes[2] != versao {
			return "", fmt.Errorf("confira %s e as DLLs do PostgreSQL %s, incluindo o Visual C++ Redistributable x64", nome, serie)
		}
	}
	return versao, nil
}
func (n *instancia) iniciar(ctx context.Context) error {
	if n.fechar != nil {
		return nil
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return errors.New("porta local indisponível")
	}
	n.porta = strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	cmd := n.comando(ctx, "postgres", "-D", n.dados(), "-h", "127.0.0.1", "-p", n.porta, "-c", "max_connections=30", "-c", "shared_buffers=64MB", "-c", "log_min_error_statement=panic")
	fechar, e := iniciarServidor(cmd)
	if e != nil {
		return fmt.Errorf("falha ao iniciar PostgreSQL restrito: %w", e)
	}
	ctx, fim := context.WithTimeout(ctx, 40*time.Second)
	defer fim()
	for ctx.Err() == nil {
		b, e := n.comando(ctx, "psql", "-XAt", "-d", "postgres", "-c", "SHOW server_version").Output()
		if e == nil && Serie(strings.TrimSpace(string(b))) == n.Serie {
			n.fechar = fechar
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	fechar()
	return errors.New("PostgreSQL local não respondeu com a versão e autenticação esperadas")
}
func (n *instancia) parar() error {
	if n.fechar == nil {
		return nil
	}
	ctx, fim := context.WithTimeout(context.Background(), 20*time.Second)
	defer fim()
	e := n.comando(ctx, "pg_ctl", "-D", n.dados(), "-m", "fast", "-w", "stop").Run()
	n.fechar()
	n.fechar = nil
	if e != nil {
		return errors.New("encerramento normal não confirmado. Confira a recuperação ao iniciar")
	}
	return nil
}
func EncerrarRuntime(ctx context.Context) {
	if g := gerente(ctx); g != nil {
		g.mu.Lock()
		defer g.mu.Unlock()
		for _, n := range g.servidores {
			n.parar()
		}
	}
}

func (n *instancia) inicializar(ctx context.Context) error {
	if n.comando(ctx, "initdb", "-U", "postgres", "-D", n.dados(), "-A", "trust", "--locale=C", "-E", "UTF8").Run() != nil {
		return errors.New("falha no initdb local. Confira caminho, permissões e bibliotecas")
	}
	// Nenhum servidor TCP é iniciado antes da substituição do pg_hba.conf.
	metodo := "scram-sha-256"
	if n.Serie == "9.3" {
		metodo = "md5"
	}
	hba := "host all mx_local,mx_leitor 127.0.0.1/32 " + metodo + "\n"
	if os.WriteFile(filepath.Join(n.dados(), "pg_hba.conf"), []byte(hba), 0600) != nil {
		return errors.New("falha ao limitar autenticação")
	}
	c := n.comando(ctx, "postgres", "--single", "-D", n.dados(), "-c", "log_min_error_statement=panic", "postgres")
	extra := ""
	if n.Serie != "9.3" {
		extra = "GRANT pg_read_all_data TO mx_leitor;\n"
	}
	c.Stdin = strings.NewReader("CREATE ROLE mx_local LOGIN CREATEDB PASSWORD '" + n.Senha + "';\nCREATE ROLE mx_leitor LOGIN PASSWORD '" + n.Leitor + "';\n" + extra)
	if c.Run() != nil {
		return errors.New("falha ao preparar papéis locais")
	}
	if e := n.iniciar(ctx); e != nil {
		return e
	}
	if n.comando(ctx, "createdb", "analise").Run() != nil {
		return errors.New("falha ao criar banco local")
	}
	return nil
}

func (g *Gerente) abrir(id, serie string, criar bool) (*instancia, error) {
	if !regexp.MustCompile("^[A-Z2-7]{26}$").MatchString(id) {
		return nil, errors.New("identificador nativo inválido")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if n := g.servidores[id]; n != nil && !criar {
		return n, nil
	}
	base := filepath.Join(g.raiz, "ambientes", id)
	arq := filepath.Join(base, "acesso")
	var cred credencial
	if criar {
		if os.MkdirAll(filepath.Dir(base), 0700) != nil || os.Mkdir(base, 0700) != nil {
			return nil, errors.New("falha ao criar diretório exclusivo")
		}
		cred = credencial{serie, rand.Text(), rand.Text()}
		b, _ := json.Marshal(cred)
		if os.WriteFile(arq, g.cofre.Seal(nil, nil, b, []byte(id)), 0600) != nil {
			return nil, errors.New("falha no cofre local")
		}
	} else {
		b, e := os.ReadFile(arq)
		if e != nil {
			return nil, errors.New("ambiente nativo indisponível")
		}
		aberto, e := g.cofre.Open(nil, nil, b, []byte(id))
		if e != nil || json.Unmarshal(aberto, &cred) != nil {
			return nil, errors.New("credenciais do ambiente indisponíveis")
		}
	}
	p, ok := pacoteSerie(cred.Serie)
	if !ok || !g.instalado(p) {
		return nil, errors.New("reinstale a versão do ambiente")
	}
	n := &instancia{credencial: cred, base: base, bin: filepath.Join(g.pasta(p), "bin")}
	g.servidores[id] = n
	return n, nil
}
func (g *Gerente) controlar(ctx context.Context, a ambiente, acao string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := a.local
	switch acao {
	case "remover", "parar":
		if e := n.parar(); e != nil {
			return "Unavailable", e
		}
		if acao == "remover" {
			if os.RemoveAll(n.base) != nil {
				return "Unavailable", errors.New("falha ao remover ambiente nativo")
			}
			delete(g.servidores, a.id)
			return "Removed", nil
		}
	case "iniciar":
		if e := n.iniciar(ctx); e != nil {
			return "Unavailable", e
		}
	}
	if n.fechar == nil {
		return "Stopped", nil
	}
	if n.comando(ctx, "psql", "-XAt", "-d", "analise", "-c", "SELECT 1").Run() != nil {
		return "Unavailable", errors.New("PostgreSQL local indisponível")
	}
	return "Available", nil
}

func (g *Gerente) preparar(ctx context.Context, serie string, tamanho int64, fn func(ambiente) error, reter ...Retencao) (erro error) {
	p, ok := pacoteSerie(serie)
	if !ok || !g.instalado(p) {
		return fmt.Errorf("instale o PostgreSQL %s em Runtimes antes de continuar", serie)
	}
	if _, e := verificarBinarios(ctx, g.pasta(p), serie); e != nil {
		return e
	}
	livre, e := livreLocal(g.raiz)
	if e != nil || tamanho > (livre-256*1024*1024)/2 {
		return errors.New("espaço insuficiente para ambiente local")
	}
	id := rand.Text()
	if len(reter) > 0 {
		id = reter[0].ID
	}
	n, e := g.abrir(id, serie, true)
	if e != nil {
		return e
	}
	a := ambiente{local: n, id: id, serie: serie}
	defer func() {
		if erro != nil || len(reter) == 0 {
			_, e := g.controlar(ctx, a, "remover")
			erro = errors.Join(erro, e)
		}
	}()
	if len(reter) > 0 {
		if e := reter[0].Registrar("local:" + id); e != nil {
			return e
		}
	}
	return fn(a)
}
func (n *instancia) ferramenta(ctx context.Context, entrada io.Reader, saida, diagnostico io.Writer, nome string, args ...string) error {
	switch nome {
	case "pg_dump", "psql", "pg_restore", "pg_isready", "vacuumdb", "pg_ctl", "createdb", "postgres", "initdb":
	default:
		return errors.New("ferramenta local não permitida")
	}
	args = append([]string{}, args...)
	for i, arg := range args {
		switch arg {
		case "/tmp":
			if i > 0 && args[i-1] == "-h" {
				args[i] = "127.0.0.1"
			}
		case "--file=/dev/null":
			args[i] = "--file=-"
			saida = io.Discard
		case copia:
			args[i] = filepath.Join(n.base, "backup")
		}
	}
	// Scripts passam sempre pelo cliente moderno com chave imprevisível.
	if nome == "psql" && len(args) >= 2 && args[len(args)-2] == "-f" {
		g := gerente(ctx)
		p, _ := pacoteSerie("18")
		if g == nil || !g.instalado(p) {
			return errors.New("instale PostgreSQL 18 para ler scripts SQL")
		}
		f, e := os.Open(args[len(args)-1])
		if e != nil {
			return e
		}
		defer f.Close()
		entrada, e = scriptRestrito(f)
		if e != nil {
			return e
		}
		args[len(args)-1] = "-"
		cliente := *n
		cliente.bin = filepath.Join(g.pasta(p), "bin")
		n = &cliente
	}
	c := n.comando(ctx, nome, args...)
	c.Stdin = entrada
	c.Stdout = saida
	c.Stderr = diagnostico
	return c.Run()
}

func prepararNativo(ctx context.Context, papel, serie, caminho string, b Backup, avisar func(string), r Retencao) (string, error) {
	var versao string
	e := gerente(ctx).preparar(ctx, serie, b.Bytes, func(a ambiente) error {
		avisar("Preparando PostgreSQL " + serie + " no Windows")
		if papel == "origem" {
			f, e := identificar(ctx, caminho)
			if e != nil || f.Formato != b.Formato || f.Bytes != b.Bytes || f.Categoria != "Lógico" {
				return errors.New("reimporte o backup lógico")
			}
			soma, e := a.enviar(ctx, f, avisar)
			if e != nil || soma != b.SHA256 {
				return errors.New("cópia alterada ou indisponível")
			}
			if e = a.inicializar(ctx); e != nil {
				return e
			}
			if e = a.carregar(ctx, f, avisar); e != nil {
				return e
			}
		} else if e := a.inicializar(ctx); e != nil {
			return e
		}
		saida, e := a.executar(ctx, "psql", "-XAt", "-d", "analise", "-c", "SHOW server_version")
		if e != nil || len(strings.Fields(string(saida))) == 0 {
			return errors.New("servidor local indisponível")
		}
		versao = strings.Fields(string(saida))[0]
		if Serie(versao) != serie {
			return errors.New("versão local inesperada")
		}
		return ctx.Err()
	}, r)
	return versao, e
}

// O pg_dump recente envolve o SQL em um par de metacomandos. Substituímos
// apenas esse envelope por uma chave que o arquivo não pode antecipar.
func scriptRestrito(f *os.File) (io.Reader, error) {
	info, e := f.Stat()
	if e != nil {
		return nil, e
	}
	inicio, fim := int64(0), info.Size()
	b := make([]byte, 4096)
	n, _ := f.ReadAt(b, 0)
	r := regexp.MustCompile("(?m)^\\\\restrict ([A-Za-z0-9]+)\\r?\\n")
	if m := r.FindSubmatchIndex(b[:n]); m != nil {
		for _, linha := range strings.Split(string(b[:m[0]]), "\n") {
			if l := strings.TrimSpace(linha); l != "" && !strings.HasPrefix(l, "--") {
				return nil, errors.New("início de script não reconhecido")
			}
		}
		chave := string(b[m[2]:m[3]])
		inicio = int64(m[1])
		pos := max(int64(0), fim-4096)
		n, _ = f.ReadAt(b, pos)
		fimRestrito := regexp.MustCompile("(?m)^\\\\unrestrict " + chave + "[\\r\\n]*\\z").FindIndex(b[:n])
		if fimRestrito == nil || pos+int64(fimRestrito[0]) < inicio {
			return nil, errors.New("script restrito incompleto")
		}
		fim = pos + int64(fimRestrito[0])
	}
	return io.MultiReader(strings.NewReader("\\restrict "+rand.Text()+"\n"), io.NewSectionReader(f, inicio, fim-inicio)), nil
}
