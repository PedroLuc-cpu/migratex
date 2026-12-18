package studio

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

const VersaoAnalisador = "1.0"

type Limites struct {
	Objetos, Arquivos, Segundos int
	Bytes                       int64
}
type Entrada struct {
	ID, Tipo, TipoDado, Banco, Esquema, Nome, Owner, Definicao, DumpID, Origem, Cobertura, Observacao string
	Dependencias                                                                                      []string
}
type Alerta struct{ Nivel, Mensagem string }
type Analise struct {
	Versao, Formato, Metodo, Ferramenta          string
	Data                                         time.Time
	Bancos, Confirmados, Parciais, NaoSuportados int
	Objetos                                      []Entrada
	Avisos                                       []Alerta
	Fisico                                       map[string]string
}
type coletor struct {
	Analise
	limite       Limites
	avisar       func(string)
	bytes        int
	interrompido bool
}

func (c *coletor) alerta(nivel, msg string) {
	a := Alerta{nivel, msg}
	for _, v := range c.Avisos {
		if v == a {
			return
		}
	}
	if len(c.Avisos) < 80 {
		c.Avisos = append(c.Avisos, a)
		c.avisar(nivel + " · " + msg)
	}
}
func (c *coletor) adicionar(o Entrada) int {
	if len(c.Objetos) >= c.limite.Objetos || c.bytes > 12<<20 {
		c.interrompido = true
		c.alerta("Aviso", "Inventário parcial por limite de objetos ou metadados.")
		return -1
	}
	if len(o.Definicao) > 4096 {
		o.Definicao = ""
		o.Cobertura = "Partial"
		o.Observacao = "Definição extensa omitida"
	}
	if len(o.Nome)+len(o.Banco)+len(o.Esquema)+len(o.Owner) > 2048 {
		c.alerta("Aviso", "Identificador extenso omitido.")
		c.NaoSuportados++
		return -1
	}
	o.ID = strconv.Itoa(len(c.Objetos) + 1)
	if o.Origem == "" {
		o.Origem = c.Metodo
	}
	if o.Cobertura == "" {
		o.Cobertura = "Confirmed"
	}
	c.bytes += len(o.Nome) + len(o.Esquema) + len(o.Owner) + len(o.Banco) + len(o.Definicao) + len(strings.Join(o.Dependencias, "")) + 192
	c.Objetos = append(c.Objetos, o)
	n := len(c.Objetos)
	if n == 1 || n%1000 == 0 {
		c.avisar(fmt.Sprintf("%d entradas encontradas", n))
	}
	return n - 1
}
func (c *coletor) concluir() {
	bancos := map[string]bool{}
	for _, o := range c.Objetos {
		if o.Tipo == "DATABASE" {
			bancos[o.Nome] = true
		}
		if o.Banco != "" {
			bancos[o.Banco] = true
		}
		switch o.Cobertura {
		case "Confirmed":
			c.Confirmados++
		case "Unsupported":
			c.NaoSuportados++
		default:
			c.Parciais++
		}
	}
	c.Bancos = len(bancos)
	if c.Parciais > 0 {
		c.alerta("Informação", "Entradas parciais contêm somente os atributos encontrados. Proprietário ausente não implica falta de permissões.")
	}
	c.alerta("RequiresRestore", "Registros, cardinalidade, tamanho das relações e integridade dos dados não foram verificados.")
	c.avisar(fmt.Sprintf("%d entradas · %d avisos e limitações", len(c.Objetos), len(c.Avisos)))
}
func Analisar(ctx context.Context, caminho string, b Backup, l Limites, avisar func(string)) (Analise, error) {
	if l.Objetos <= 0 || l.Objetos > 50000 {
		l.Objetos = 20000
	}
	if l.Arquivos <= 0 || l.Arquivos > 500000 {
		l.Arquivos = 100000
	}
	if l.Bytes <= 0 || l.Bytes > 1<<40 {
		l.Bytes = 256 << 30
	}
	if l.Segundos <= 0 || l.Segundos > 7200 {
		l.Segundos = 1800
	}
	c := coletor{Analise: Analise{Versao: VersaoAnalisador, Formato: b.Formato, Data: time.Now().UTC(), Objetos: []Entrada{}}, limite: l, avisar: avisar}
	ctx, fim := context.WithTimeout(ctx, time.Duration(l.Segundos)*time.Second)
	defer fim()
	if b.SHA256 == "" || b.Bytes > l.Bytes || b.Arquivos > l.Arquivos {
		return c.Analise, errors.New("assinatura ausente ou backup acima dos limites da análise")
	}
	avisar("Conferindo a fonte importada")
	f, e := identificar(ctx, caminho)
	if e != nil || f.Formato != b.Formato || f.Bytes != b.Bytes || f.Arquivos > l.Arquivos {
		return c.Analise, errors.New("backup alterado, incompleto ou inacessível. Confira a origem e reimporte")
	}
	switch b.Formato {
	case "SQL", "SQL Cluster":
		c.Metodo = "SQL incremental"
		avisar("Analisando comandos e ignorando registros COPY")
		e = c.arquivoSQL(ctx, f, b)
	case "custom", "tar", "directory":
		c.Metodo = "TOC"
		e = c.arquivoTOC(ctx, f, b)
	case "PGDATA", "TAR físico":
		c.Metodo = "Estrutura física"
		e = c.arquivoFisico(ctx, f, b)
	default:
		e = errors.New("formato sem analisador")
	}
	if ctx.Err() != nil {
		return Analise{}, errors.New("leitura cancelada ou tempo limite atingido")
	}
	if e != nil {
		return Analise{}, e
	}
	c.concluir()
	return c.Analise, nil
}
func (c *coletor) arquivoSQL(ctx context.Context, f fonte, b Backup) error {
	raiz, e := os.OpenRoot(f.raiz)
	if e != nil {
		return errors.New("origem SQL indisponível")
	}
	defer raiz.Close()
	arq, e := raiz.Open(f.Nome)
	if e != nil {
		return errors.New("arquivo SQL indisponível")
	}
	defer arq.Close()
	h := sha256.New()
	leitura := io.TeeReader(io.LimitReader(leituraTar{ctx, arq}, b.Bytes+1), h)
	if e = c.sql(leitura, b.Formato == "SQL Cluster"); e != nil {
		return e
	}
	if _, e = io.Copy(io.Discard, leitura); e != nil || fmt.Sprintf("%x", h.Sum(nil)) != b.SHA256 {
		return errors.New("SQL alterado ou leitura incompleta. Reimporte o backup")
	}
	return nil
}
