package studio

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"io"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Pedido struct {
	Acao, Confirmacao, Classe, Objeto, Esquema, Tipo, Busca, Ordem, Campo, Linha string
	Desc                                                                         bool
	Limite, Inicio, Tempo                                                        int
	Cursor                                                                       []string
	Filtros                                                                      []Filtro
}
type Filtro struct{ Coluna, Operador, Valor string }
type Referencia struct{ ID, Container string }

func (r Referencia) localizar(ctx context.Context) (ambiente, bool, error) {
	if strings.HasPrefix(r.Container, "local:") {
		g := gerente(ctx)
		if g == nil || r.Container != "local:"+r.ID {
			return ambiente{}, false, errors.New("referência local inválida")
		}
		n, e := g.abrir(r.ID, "", false)
		if e != nil {
			return ambiente{}, false, e
		}
		return ambiente{local: n, id: r.ID, serie: n.Serie}, n.fechar != nil, nil
	}
	a, e := motor(ctx)
	if e != nil || !regexp.MustCompile("^[0-9a-f]{64}$").MatchString(r.Container) || r.ID == "" {
		return a, false, errors.New("referência local indisponível")
	}
	a.id = r.Container
	b, e := a.rodar(ctx, nil, 512, "inspect", "--type", "container", "--format", `{{.Id}} {{.HostConfig.NetworkMode}} {{index .Config.Labels "migratex.inspecao"}} {{.State.Status}} {{index .Config.Labels "migratex.serie"}}`, a.id)
	prefixo := a.id + " none " + r.ID + " "
	if e != nil || !strings.HasPrefix(string(b), prefixo) {
		return a, false, errors.New("ambiente ausente ou identificação divergente")
	}
	campos := strings.Fields(strings.TrimPrefix(string(b), prefixo))
	if len(campos) > 1 {
		a.serie = campos[1]
	}
	return a, len(campos) > 0 && campos[0] == "running", nil
}
func (r Referencia) Controlar(ctx context.Context, acao string) (string, error) {
	estado, err := r.controlar(ctx, acao)
	if acao == "estado" && err != nil && aguardarLeitura(ctx) {
		return r.controlar(ctx, acao)
	}
	return estado, err
}

// O Docker local pode falhar temporariamente durante uma sondagem.
// Nunca repetir criação, alteração de estado ou aprovação.
func aguardarLeitura(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(400 * time.Millisecond):
		return ctx.Err() == nil
	}
}

func (r Referencia) controlar(ctx context.Context, acao string) (string, error) {
	a, ativo, e := r.localizar(ctx)
	if e != nil {
		return "Unavailable", e
	}
	if a.local != nil {
		return gerente(ctx).controlar(ctx, a, acao)
	}
	if acao == "remover" {
		if _, e = a.rodar(ctx, nil, 0, "rm", "-fv", a.id); e != nil {
			return "Unavailable", errors.New("falha ao remover o ambiente")
		}
		return "Removed", nil
	}
	if !ativo {
		if acao != "iniciar" {
			return "Stopped", nil
		}
		if _, e = a.rodar(ctx, nil, 0, "start", a.id); e != nil {
			return "Unavailable", errors.New("Docker não iniciou o ambiente")
		}
	}
	_, e = a.executar(ctx, "pg_isready", "-h", "/tmp", "-d", "analise")
	if acao == "parar" {
		if e == nil {
			_, e = a.executar(ctx, "pg_ctl", "-D", a.pasta()+"/analise", "-w", "stop")
			if e != nil {
				return "Unavailable", errors.New("não foi possível parar o PostgreSQL")
			}
		}
		if _, e = a.rodar(ctx, nil, 0, "stop", "-t", "3", a.id); e != nil {
			return "Unavailable", errors.New("falha ao parar o contêiner")
		}
		return "Stopped", nil
	}
	if acao == "iniciar" && e != nil {
		_, e = a.executar(ctx, "pg_ctl", "-D", a.pasta()+"/analise", "-l", a.pasta()+"/servidor.log", "-o", "-k /tmp -c listen_addresses=''", "-w", "start")
	}
	if e != nil {
		return "Unavailable", errors.New("PostgreSQL indisponível")
	}
	return "Available", nil
}

// O transporte repassa somente bytes do protocolo pgx ao socket Unix do
// contêiner. Não há shell, parâmetros do usuário, TCP ou montagem do host.
const ponte = `my $s=IO::Socket::UNIX->new(Peer=>q(/tmp/.s.PGSQL.5432)) or die;
my $sel=IO::Select->new(\*STDIN,$s);
while(1){for my $in ($sel->can_read){
my $n=sysread($in,my $buf,65536);exit unless $n;
my $out=fileno($in)==0?$s:\*STDOUT;
while(length $buf){my $w=syswrite($out,$buf);exit unless $w;substr($buf,0,$w,q());}}}`

func (a ambiente) conectar(ctx context.Context, tempo int) (*pgx.Conn, error) {
	c, e := pgx.ParseConfig("host=localhost user=mx_leitor dbname=analise sslmode=disable port=5432")
	if e != nil {
		return nil, e
	}
	c.Fallbacks = nil
	c.Password = ""
	c.RuntimeParams = map[string]string{"search_path": "pg_catalog", "default_transaction_read_only": "on", "statement_timeout": strconv.Itoa(tempo * 1000), "lock_timeout": "2000", "TimeZone": "UTC", "row_security": "off"}
	if a.local != nil {
		c.Host = "127.0.0.1"
		porta, _ := strconv.Atoi(a.local.porta)
		c.Port = uint16(porta)
		c.Password = a.local.Leitor
		return pgx.ConnectConfig(ctx, c)
	}
	c.DialFunc = func(_ context.Context, _, _ string) (net.Conn, error) {
		cliente, remoto := net.Pipe()
		cmd := exec.CommandContext(ctx, a.docker, "--host", a.endpoint, "exec", "-i", a.id, "perl", "-MIO::Socket::UNIX", "-MIO::Select", "-e", ponte)
		silencioso(cmd)
		cmd.Stdout = remoto
		entrada, e := cmd.StdinPipe()
		if e == nil {
			e = cmd.Start()
		}
		if e != nil {
			cliente.Close()
			remoto.Close()
			return nil, e
		}
		go func() { defer entrada.Close(); io.Copy(entrada, remoto) }()
		go func() { defer remoto.Close(); cmd.Wait() }()
		return cliente, nil
	}
	return pgx.ConnectConfig(ctx, c)
}
func (r Referencia) Consultar(ctx context.Context, p Pedido) (any, error) {
	a, ativo, e := r.localizar(ctx)
	if e != nil || !ativo {
		return nil, errors.New("ambiente de análise indisponível")
	}
	if p.Tempo < 1 || p.Tempo > 60 {
		p.Tempo = 15
	}
	ctx, cancelar := context.WithTimeout(ctx, time.Duration(p.Tempo)*time.Second)
	defer cancelar()
	c, e := a.conectar(ctx, p.Tempo)
	if e != nil {
		return nil, errors.New("falha ao conectar ao leitor isolado")
	}
	defer c.Close(ctx)
	tx, e := c.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return nil, errors.New("falha ao iniciar leitura")
	}
	defer tx.Rollback(ctx)
	switch p.Acao {
	case "resumo":
		return resumo(ctx, tx)
	case "objetos":
		return objetos(ctx, tx, p)
	case "detalhes", "dados", "campo":
		return inspecionar(ctx, tx, p)
	case "inventario":
		return inventariar(ctx, tx)
	}
	return nil, errors.New("consulta desconhecida")
}
