package studio

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Versao struct{ Serie, Imagem, Suporte string }

func Serie(v string) string {
	p := strings.Split(v, ".")
	if p[0] == "9" && len(p) > 1 {
		return "9." + p[1]
	}
	return p[0]
}
func (a ambiente) pasta() string {
	if a.local != nil {
		return a.local.base
	}
	if a.serie != "" && (strings.HasPrefix(a.serie, "9.") || a.serie < "18") {
		return pasta + "/data"
	}
	return pasta
}

func catalogoLocal(tags string) []Versao {
	locais := map[string]string{}
	fim := map[string]string{"15": "2027-11-11", "16": "2028-11-09", "17": "2029-11-08", "18": "2030-11-14", "19": "2031-11-19"}
	padrao := regexp.MustCompile(`^postgres:(9\.[3-6]|[1-9][0-9])(-bookworm|-trixie)?$`)
	for _, tag := range strings.Fields(tags) {
		m := padrao.FindStringSubmatch(tag)
		if m != nil && (locais[m[1]] == "" || m[2] == "-bookworm" || !strings.HasSuffix(locais[m[1]], "-bookworm") && tag < locais[m[1]]) {
			locais[m[1]] = tag
		}
	}
	var lista []Versao
	hoje := time.Now().UTC().Format("2006-01-02")
	for i := 99; i >= 6; i-- {
		s := strconv.Itoa(i)
		if i < 10 {
			s = "9." + strconv.Itoa(i-3)
		}
		if i > 19 && locais[s] == "" {
			continue
		}
		situacao := "Suporte encerrado"
		if i > 19 {
			situacao = "Suporte não verificado"
		} else if fim[s] >= hoje {
			situacao = "Suporte até " + fim[s]
		}
		lista = append(lista, Versao{s, locais[s], situacao})
	}
	return lista
}
func Versoes(ctx context.Context) ([]Versao, error) {
	if Nativo(ctx) {
		return gerente(ctx).versoes(), nil
	}
	ctx, fim := context.WithTimeout(ctx, 10*time.Second)
	defer fim()
	a, e := motor(ctx)
	if e != nil {
		return nil, e
	}
	b, e := a.rodar(ctx, nil, 65536, "image", "ls", "--format", "{{.Repository}}:{{.Tag}}", "postgres")
	if e != nil {
		return nil, errors.New("inicie o Docker local para consultar as imagens")
	}
	return catalogoLocal(string(b)), nil
}
func Baixar(ctx context.Context, serie string) error {
	for _, v := range catalogoLocal("") {
		if v.Serie == serie {
			a, e := motor(ctx)
			if e != nil {
				return e
			}
			_, e = a.rodar(ctx, nil, 0, "pull", "docker.io/library/postgres:"+serie)
			if e != nil {
				return errors.New("falha ao baixar a imagem oficial. Confira rede, arquitetura e disponibilidade da série")
			}
			return nil
		}
	}
	return errors.New("série fora do catálogo de downloads")
}
func imagemLocal(ctx context.Context, serie string) (string, error) {
	lista, e := Versoes(ctx)
	if e != nil {
		return "", e
	}
	for _, v := range lista {
		if v.Serie != serie || v.Imagem == "" {
			continue
		}
		a, e := motor(ctx)
		if e != nil {
			return "", e
		}
		b, e := a.rodar(ctx, nil, 4096, "image", "inspect", "--format", "{{.Id}} {{json .RepoDigests}}", v.Imagem)
		if e == nil && regexp.MustCompile(`^sha256:[a-f0-9]{64} .*"postgres@sha256:[a-f0-9]{64}"`).Match(b) {
			return string(b[:71]), nil
		}
	}
	return "", errors.New("imagem oficial indisponível ou sem digest do repositório postgres")
}

func SerieDisponivel(serie string) bool {
	for _, v := range catalogoLocal("") {
		if v.Serie == serie {
			return true
		}
	}
	return false
}

func ValidarPapel(papel, serie string, b Backup) error {
	n, _ := strconv.Atoi(serie)
	switch papel {
	case "destino":
		if n >= 17 && n <= 99 && strconv.Itoa(n) == serie {
			return nil
		}
	case "origem":
		if b.Formato == "PGDATA" && (serie == "17" || serie == "18") && b.Versao == serie {
			return nil
		}
		if (b.Validacao == "Valid" || b.Validacao == "Warning") && (b.Formato == "SQL" || b.Formato == "custom" || b.Formato == "tar" || b.Formato == "directory") && (b.Versao == "" || Serie(b.Versao) == serie) && regexp.MustCompile(`^(9\.[3-6]|[1-9][0-9])$`).MatchString(serie) {
			return nil
		}
	}
	return errors.New("papel, série ou formato não permitido para este ambiente")
}

func Preparar(ctx context.Context, papel, serie, caminho string, b Backup, avisar func(string), r Retencao) (string, error) {
	if e := ValidarPapel(papel, serie, b); e != nil {
		return "", e
	}
	if Nativo(ctx) {
		if papel == "origem" && b.Formato == "PGDATA" {
			return "", errors.New("PGDATA requer o modo Docker")
		}
		return prepararNativo(ctx, papel, serie, caminho, b, avisar, r)
	}
	avisar("Verificando imagem local do PostgreSQL " + serie)
	ref, e := imagemLocal(ctx, serie)
	if e != nil {
		return "", e
	}
	var f fonte
	if papel == "origem" {
		f, e = identificar(ctx, caminho)
		if e != nil || (f.Categoria != "Lógico" && f.Formato != "PGDATA") || f.Formato != b.Formato || f.Bytes != b.Bytes || b.SHA256 == "" {
			return "", errors.New("reimporte o backup antes de restaurar")
		}
	}
	var versao string
	e = isolarImagem(ctx, f.Bytes, func(a ambiente) error {
		avisar("Conferindo binários no contêiner sem rede")
		padrao := regexp.MustCompile(`\(PostgreSQL\) ([0-9]+(?:\.[0-9]+)+)(?: |$)`)
		for _, nome := range []string{"postgres", "pg_ctl", "initdb", "createdb", "pg_dump", "pg_restore", "psql", "pg_isready"} {
			saida, err := a.executar(ctx, nome, "--version")
			m := padrao.FindStringSubmatch(strings.TrimSpace(string(saida)))
			if err != nil || m == nil || Serie(m[1]) != serie || versao != "" && versao != m[1] {
				return errors.New("binário ausente ou versão divergente: " + nome)
			}
			versao = m[1]
		}
		avisar("PostgreSQL " + versao + " · " + ref)
		if papel == "origem" {
			soma, err := a.enviar(ctx, f, avisar)
			if err != nil {
				return err
			}
			if soma != b.SHA256 {
				return errors.New("SHA-256 divergente. Nenhum SQL executado")
			}
		}
		banco := "analise"
		if f.Formato == "PGDATA" {
			banco = "postgres"
			if err := a.recuperarBase(ctx, f, avisar); err != nil {
				return err
			}
		} else {
			avisar("Inicializando banco vazio em volume privado")
			if err := a.inicializar(ctx); err != nil {
				return err
			}
			if papel == "origem" {
				if err := a.carregar(ctx, f, avisar); err != nil {
					return err
				}
			}
		}
		saida, err := a.executar(ctx, "psql", "-XAt", "-h", "/tmp", "-d", banco, "-c", "SHOW server_version")
		campos := strings.Fields(string(saida))
		if err != nil || len(campos) == 0 || campos[0] != versao {
			return errors.New("falha ao verificar a versão do servidor isolado")
		}
		return ctx.Err()
	}, ref, serie, r)
	return versao, e
}
