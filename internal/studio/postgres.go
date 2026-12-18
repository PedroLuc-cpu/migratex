package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pedroluc-cpu/migratex/internal/catalogo"
)

const imagem = "postgres:18-bookworm"
const pasta = "/var/lib/postgresql"
const copia = pasta + "/backup"

type Objeto struct {
	Esquema, Tipo, Nome          string
	Bytes                        int64
	Colunas, Indices, Restricoes int
}
type Inventario struct {
	Workspace, Servidor string
	Objetos             []Objeto
	Parcial             bool
}
type limite struct {
	bytes.Buffer
	max int
}

func (l *limite) Write(p []byte) (int, error) {
	n := len(p)
	if l.Len() < l.max {
		l.Buffer.Write(p[:min(n, l.max-l.Len())])
	}
	return n, nil
}

type ambiente struct {
	local                       *instancia
	docker, id, endpoint, serie string
}

func (a ambiente) rodar(ctx context.Context, entrada io.Reader, maximo int, args ...string) ([]byte, error) {
	return a.rodarComDiagnostico(ctx, entrada, maximo, io.Discard, args...)
}
func (a ambiente) rodarComDiagnostico(ctx context.Context, entrada io.Reader, maximo int, diagnostico io.Writer, args ...string) ([]byte, error) {
	saida := &limite{max: maximo}
	e := a.processo(ctx, entrada, saida, diagnostico, args...)
	return saida.Bytes(), e
}
func (a ambiente) processo(ctx context.Context, entrada io.Reader, saida, diagnostico io.Writer, args ...string) error {
	if a.endpoint != "" {
		args = append([]string{"--host", a.endpoint}, args...)
	}
	c := exec.CommandContext(ctx, a.docker, args...)
	silencioso(c)
	c.Stdin = entrada
	c.Stdout = saida
	c.Stderr = diagnostico
	c.WaitDelay = 3 * time.Second
	return c.Run()
}
func (a ambiente) executar(ctx context.Context, args ...string) ([]byte, error) {
	if a.local != nil {
		b := &limite{max: 4 << 20}
		e := a.local.ferramenta(ctx, nil, b, io.Discard, args[0], args[1:]...)
		return b.Bytes(), e
	}
	return a.rodar(ctx, nil, 4<<20, append([]string{"exec", a.id}, args...)...)
}
func motor(ctx context.Context) (ambiente, error) {
	bin, e := exec.LookPath("docker")
	if e != nil && runtime.GOOS == "windows" {
		bin = filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "DockerDesktop", "resources", "bin", "docker.exe")
	}
	if !filepath.IsAbs(bin) {
		return ambiente{}, errors.New("instale o Docker e disponibilize o executável no PATH")
	}
	a := ambiente{docker: bin}
	endpoint, e := a.rodar(ctx, nil, 1024, "context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
	if host := os.Getenv("DOCKER_HOST"); host != "" {
		endpoint = []byte(host)
	}
	if e != nil || !(bytes.HasPrefix(endpoint, []byte("unix:///")) || bytes.HasPrefix(endpoint, []byte("npipe:////./pipe/"))) {
		return ambiente{}, errors.New("selecione um Docker local no computador")
	}
	// Fixe o endpoint local durante toda a operação, inclusive na limpeza.
	a.endpoint = strings.TrimSpace(string(endpoint))
	return a, nil
}

type Retencao struct {
	ID        string
	Registrar func(string) error
}

func isolar(ctx context.Context, tamanho int64, fn func(ambiente) error, reter ...Retencao) (erro error) {
	if Nativo(ctx) {
		return gerente(ctx).preparar(ctx, "18", tamanho, fn, reter...)
	}
	return isolarImagem(ctx, tamanho, fn, imagem, "", reter...)
}
func isolarImagem(ctx context.Context, tamanho int64, fn func(ambiente) error, imagem, serie string, reter ...Retencao) (erro error) {
	a, e := motor(ctx)
	a.serie = serie
	if e != nil {
		return e
	}
	args := []string{"run", "--pull", "never", "-d",
		"--network", "none", "--user", "postgres", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--read-only", "--tmpfs", "/tmp:rw,nosuid,nodev,noexec,size=256m",
		"--memory", "2g", "--cpus", "2", "--pids-limit", "128", "--log-driver", "none",
		"--entrypoint", "sleep"}
	if len(reter) == 0 {
		args = append(args, "--rm", imagem, "7500")
	} else {
		args = append(args, "--label", "migratex.inspecao="+reter[0].ID, "--label", "migratex.serie="+serie, imagem, "infinity")
	}
	id, e := a.rodar(ctx, nil, 128, args...)
	a.id = strings.TrimSpace(string(id))
	if e != nil || !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(a.id) {
		return errors.New("não foi possível iniciar o ambiente. Confira o Docker e a imagem selecionada")
	}
	defer func() {
		if len(reter) > 0 && erro == nil {
			return
		}
		fim, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelar()
		if _, e := a.rodar(fim, nil, 0, "rm", "-fv", a.id); e != nil {
			erro = errors.Join(erro, errors.New("confira a limpeza do ambiente isolado no Docker"))
		}
	}()
	if len(reter) > 0 {
		if e := reter[0].Registrar(a.id); e != nil {
			return e
		}
	}
	espaco, e := a.executar(ctx, "df", "-B1", "--output=avail", a.pasta())
	partes := strings.Fields(string(espaco))
	if e != nil || len(partes) != 2 {
		return errors.New("não foi possível medir o espaço do Docker")
	}
	livre, e := strconv.ParseInt(partes[1], 10, 64)
	if e != nil || tamanho > (livre-256*1024*1024)/2 {
		return errors.New("espaço insuficiente no Docker para preparar o backup")
	}
	return fn(a)
}
func (a ambiente) enviar(ctx context.Context, f fonte, avisar func(string)) (string, error) {
	if a.local != nil {
		return f.copiarLocal(ctx, a.local.base, avisar)
	}
	r, w := io.Pipe()
	fim := make(chan error, 1)
	go func() {
		_, e := a.rodar(ctx, r, 0, "exec", "-i", a.id, "tar", "--no-same-owner", "-xf", "-", "-C", a.pasta())
		r.CloseWithError(e)
		fim <- e
	}()
	soma, e := f.copiar(ctx, w, avisar)
	w.CloseWithError(e)
	if errors.Join(e, <-fim) != nil {
		return "", errors.New("falha ao copiar o backup para o volume isolado")
	}
	return soma, nil
}

func Importar(ctx context.Context, caminho string, avisar func(string)) (Backup, error) {
	f, e := identificar(ctx, caminho)
	if e != nil {
		return f.Backup, e
	}
	avisar("Calculando SHA-256")
	f.SHA256, e = f.copiar(ctx, io.Discard, avisar)
	if e != nil {
		return f.Backup, e
	}
	f.Validacao = "RequiresManualIntervention"
	if f.Formato == "SQL Cluster" {
		f.Diagnostico = "Script de cluster. Pode incluir bancos, papéis e segredos. A restauração de um banco individual está bloqueada."
		avisar(f.Diagnostico)
		return f.Backup, nil
	}
	if f.Formato == "SQL" {
		f.Diagnostico = "Cabeçalho e marcador final conferidos. Conteúdo, compatibilidade e completude não comprovados."
		f.Validacao = "Warning"
		avisar(f.Diagnostico)
		return f.Backup, nil
	}
	if f.Categoria == "Físico" {
		avisar(f.Diagnostico)
		return f.Backup, nil
	}
	e = isolar(ctx, f.Bytes, func(a ambiente) error {
		avisar("Conferindo a cópia isolada")
		soma, e := a.enviar(ctx, f, avisar)
		if e != nil {
			return e
		}
		if soma != f.SHA256 {
			return errors.New("backup alterado durante a importação")
		}
		f.Validacao = "Invalid"
		avisar("Lendo catálogo e verificando conteúdo com pg_restore 18")
		lista, e := a.executar(ctx, "pg_restore", "--list", copia)
		if e != nil {
			return errors.New("pg_restore não reconheceu o catálogo ou a versão do backup")
		}
		f.lerVersoes(lista, "Catálogo do pg_restore")
		if _, e = a.executar(ctx, "pg_restore", "--file=/dev/null", copia); e != nil {
			return errors.New("conteúdo incompleto ou incompatível com pg_restore 18")
		}
		f.Diagnostico = "Catálogo e leitura do arquivo verificados pelo pg_restore 18. Restauração ainda não testada."
		f.Validacao = "Valid"
		return nil
	})
	return f.Backup, e
}

func Restaurar(ctx context.Context, caminho string, b Backup, avisar func(string), reter ...Retencao) (Inventario, error) {
	var inv Inventario
	f, e := identificar(ctx, caminho)
	if e != nil || f.Categoria != "Lógico" || f.Formato != b.Formato || f.Bytes != b.Bytes || b.SHA256 == "" || (b.Validacao != "Valid" && b.Validacao != "Warning") {
		return inv, errors.New("reimporte o backup antes de restaurar")
	}
	avisar("Preparando PostgreSQL de análise")
	e = isolar(ctx, f.Bytes, func(a ambiente) error {
		soma, e := a.enviar(ctx, f, avisar)
		if e != nil {
			return e
		}
		if soma != b.SHA256 {
			return errors.New("SHA-256 divergente. Nenhum SQL executado")
		}
		if e = a.inicializar(ctx); e != nil {
			return e
		}
		if e = a.carregar(ctx, f, avisar); e != nil {
			return e
		}
		avisar("Consultando o catálogo restaurado")
		consultar := func(sql string) ([]byte, error) {
			return a.executar(ctx, "psql", "-XqAt", "-h", "/tmp", "-d", "analise", "-v", "ON_ERROR_STOP=1", "-c", sql)
		}
		v, e := consultar("SHOW server_version")
		if e != nil {
			return errors.New("banco restaurado indisponível")
		}
		inv.Servidor = strings.TrimSpace(string(v))
		// O argv do psql no Windows usa a página de código do sistema.
		var linhas []byte
		if a.local != nil {
			buf := &limite{max: 4 << 20}
			e = a.executarFluxo(ctx, strings.NewReader(catalogo.ConsultaInventario()+";\n"), buf, "psql", "-XqAt", "-d", "analise", "-v", "ON_ERROR_STOP=1")
			linhas = buf.Bytes()
		} else {
			linhas, e = consultar(catalogo.ConsultaInventario())
		}
		if e != nil || len(linhas) >= 4<<20 {
			return errors.New("falha ou excesso de metadados na consulta do catálogo")
		}
		inv.Objetos = []Objeto{}
		for _, linha := range bytes.Split(bytes.TrimSpace(linhas), []byte("\n")) {
			if len(linha) == 0 {
				continue
			}
			if len(inv.Objetos) == 5000 {
				inv.Parcial = true
				break
			}
			var o Objeto
			if json.Unmarshal(linha, &o) != nil {
				return errors.New("resposta inválida do catálogo")
			}
			inv.Objetos = append(inv.Objetos, o)
		}
		if len(reter) > 0 {
			if a.local != nil {
				if _, e = consultar("GRANT USAGE ON SCHEMA public TO mx_leitor; GRANT SELECT ON ALL TABLES IN SCHEMA public TO mx_leitor"); e != nil {
					return errors.New("falha ao configurar leitor local")
				}
			} else if _, e = consultar("CREATE ROLE mx_leitor LOGIN; GRANT pg_read_all_data TO mx_leitor; ALTER ROLE mx_leitor SET client_connection_check_interval='500ms'"); e != nil {
				return errors.New("falha ao criar leitor isolado")
			}
		}
		return nil
	}, reter...)
	return inv, e
}

func (a ambiente) inicializar(ctx context.Context) error {
	if a.local != nil {
		return a.local.inicializar(ctx)
	}
	pasta := a.pasta()
	dados := pasta + "/analise"
	for _, args := range [][]string{
		{"initdb", "-D", dados, "--auth-local=trust", "--auth-host=reject", "-E", "UTF8", "--locale=C"},
		{"pg_ctl", "-D", dados, "-l", pasta + "/servidor.log", "-o", "-k /tmp -c listen_addresses=''", "-w", "start"},
		{"createdb", "-h", "/tmp", "analise"},
	} {
		if _, e := a.executar(ctx, args...); e != nil {
			return errors.New("não foi possível preparar o PostgreSQL de análise")
		}
	}

	return nil
}
func (a ambiente) carregar(ctx context.Context, f fonte, avisar func(string)) error {
	copia := a.pasta() + "/backup"
	avisar("Restaurando em banco novo")
	args := []string{"pg_restore", "-h", "/tmp", "-d", "analise", "--no-owner", "--no-privileges", "--exit-on-error", copia}
	if a.local != nil && f.Formato != "SQL" && a.serie == "9.3" {
		lista, e := listaRestauracao(ctx, a, copia, avisar)
		if e != nil {
			return e
		}
		args = append(args[:len(args)-1], lista, copia)
	}
	if f.Formato == "SQL" {
		args = []string{"psql", "-X", "-h", "/tmp", "-d", "analise", "-v", "ON_ERROR_STOP=1", "-f", copia}
	}
	if _, e := a.executar(ctx, args...); e != nil {
		return errors.New("restauração falhou. Confira versão, espaço, extensões e papéis exigidos pelo dump")
	}

	return nil
}

func (a ambiente) executarFluxo(ctx context.Context, entrada io.Reader, saida io.Writer, args ...string) error {
	if a.local != nil {
		return a.local.ferramenta(ctx, entrada, saida, io.Discard, args[0], args[1:]...)
	}
	prefixo := []string{"exec"}
	if entrada != nil {
		prefixo = append(prefixo, "-i")
	}
	return a.processo(ctx, entrada, saida, io.Discard, append(append(prefixo, a.id), args...)...)
}
func (a ambiente) espaco(ctx context.Context) (int64, error) {
	if a.local != nil {
		return livreLocal(a.local.base)
	}
	saida, e := a.executar(ctx, "df", "-B1", "--output=avail", a.pasta())
	campos := strings.Fields(string(saida))
	if e != nil || len(campos) != 2 {
		return 0, errors.New("falha ao medir volume")
	}
	return strconv.ParseInt(campos[1], 10, 64)
}
func (a ambiente) temporario(ctx context.Context, tamanho int64, fn func(ambiente) error) error {
	if a.local != nil {
		return gerente(ctx).preparar(ctx, a.serie, tamanho, fn)
	}
	img, e := a.imagemRetida(ctx)
	if e != nil {
		return e
	}
	return isolarImagem(ctx, tamanho, fn, img, a.serie)
}
