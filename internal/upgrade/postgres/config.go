package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
	"go.yaml.in/yaml/v3"
)

type Servidor struct {
	URL      string `yaml:"-" json:"-"`
	Variavel string `yaml:"dsn_env"`
	Binarios string `yaml:"bin_dir"`
	Dados    string `yaml:"data_dir"`
	Local    bool   `yaml:"allow_local_plaintext"`
}
type Configuracao struct {
	Servidores   map[string]Servidor `yaml:"servers"`
	Timeout      time.Duration       `yaml:"timeout"`
	Pasta        string              `yaml:"state_dir"`
	Verificacoes map[string]string   `yaml:"checks"`
}
type Adaptador struct{ Configuracao }
type acesso struct {
	Servidor

	usuario, senha, banco, porta, host, ssl, dsn string
}

func Abrir(caminho string) (u.Servico, error) {
	dados, erro := os.ReadFile(caminho)
	if erro != nil {
		return u.Servico{}, fmt.Errorf("ler configuração de upgrade: %w", erro)
	}
	cfg := Configuracao{Timeout: time.Hour, Pasta: ".migratex-upgrade"}
	leitor := yaml.NewDecoder(bytes.NewReader(dados))
	leitor.KnownFields(true)
	if leitor.Decode(&cfg) != nil || leitor.Decode(new(any)) != io.EOF || cfg.Timeout <= 0 || len(cfg.Servidores) == 0 || cfg.Pasta == "" {
		return u.Servico{}, errors.New("configuração de upgrade inválida")
	}
	for alias, servidor := range cfg.Servidores {
		if !identificador(alias) || !identificador(servidor.Variavel) {
			return u.Servico{}, errors.New("alias ou nome da variável de conexão inválido")
		}
	}
	for nome, consulta := range cfg.Verificacoes {
		if !identificador(nome) || !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(consulta)), "SELECT ") || strings.Contains(consulta, ";") {
			return u.Servico{}, errors.New("cada verificação deve ser um SELECT booleano sem ponto e vírgula")
		}
	}
	if !filepath.IsAbs(cfg.Pasta) {
		cfg.Pasta = filepath.Join(filepath.Dir(caminho), cfg.Pasta)
	}
	pasta, erro := filepath.Abs(cfg.Pasta)
	if erro != nil {
		return u.Servico{}, erro
	}
	if erro = os.MkdirAll(pasta, 0700); erro != nil {
		return u.Servico{}, erro
	}
	info, erro := os.Lstat(pasta)
	if erro != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 && filepath.Separator == '/' {
		return u.Servico{}, errors.New("use um diretório de estado privado (0700)")
	}
	return u.Servico{Banco: Adaptador{cfg}, Pasta: pasta, TempoLimite: cfg.Timeout}, nil
}

func identificador(s string) bool {
	ok, _ := regexp.MatchString("^[a-zA-Z_][a-zA-Z0-9_-]{0,62}$", s)
	return ok
}

func (a Adaptador) acesso(alias string) (acesso, error) {
	servidor, ok := a.Servidores[alias]
	if !ok {
		return acesso{}, errors.New("alias de banco desconhecido")
	}
	dsn := servidor.URL
	if dsn == "" {
		dsn = os.Getenv(servidor.Variavel)
	}
	endereco, erro := url.Parse(dsn)
	if erro != nil || endereco.Scheme != "postgres" && endereco.Scheme != "postgresql" || endereco.User == nil || endereco.Fragment != "" {
		return acesso{}, errors.New("URL PostgreSQL ausente ou inválida")
	}
	senha, _ := endereco.User.Password()
	b := acesso{Servidor: servidor, usuario: endereco.User.Username(), senha: senha, banco: strings.TrimPrefix(endereco.Path, "/"), porta: endereco.Port(), host: endereco.Hostname(), ssl: endereco.Query().Get("sslmode"), dsn: dsn}
	if b.porta == "" || !identificador(b.banco) || !identificador(b.usuario) || b.host == "" || strings.ContainsAny(b.host, ",/\\ \r\n") || strings.ContainsAny(senha, "\r\n\x00") || endereco.RawQuery != "sslmode="+b.ssl || !(b.ssl == "verify-full" || b.ssl == "disable" && b.Local) {
		return acesso{}, errors.New("use URL com usuário, host, porta, banco e sslmode=verify-full; disable exige allow_local_plaintext")
	}
	return b, nil
}

func (b acesso) conectar(ctx context.Context) (*pgx.Conn, error) {
	cfg, erro := pgx.ParseConfig(b.dsn)
	if erro != nil {
		return nil, errors.New("configuração de conexão inválida")
	}
	if cfg.Host != b.host || cfg.Database != b.banco || cfg.User != b.usuario || cfg.Password != b.senha || cfg.Port == 0 || len(cfg.Fallbacks) > 0 {
		return nil, errors.New("conexão ambígua; use um único host com credenciais explícitas")
	}
	cfg.RuntimeParams = map[string]string{"default_transaction_read_only": "on", "search_path": "pg_catalog", "TimeZone": "UTC", "DateStyle": "ISO, YMD", "extra_float_digits": "3", "bytea_output": "hex"}
	cfg.ConnectTimeout = 10 * time.Second
	conexao, erro := pgx.ConnectConfig(ctx, cfg)
	if erro != nil {
		return nil, errors.New("não foi possível conectar ao PostgreSQL; verifique rede, TLS e autenticação")
	}
	return conexao, nil
}

func fechar(c *pgx.Conn) {
	ctx, cancelar := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelar()
	c.Close(ctx)
}
