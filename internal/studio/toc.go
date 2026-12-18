package studio

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A saída bruta pode conter SQL, senhas e caminhos. Somente o código de
// saída e os metadados selecionados são enviados ao histórico.
func (c *coletor) ferramenta(ctx context.Context, a ambiente, nome string, maximo int, args ...string) (string, error) {
	diagnostico := &limite{max: 8192}
	var saida []byte
	var e error
	if a.local != nil {
		b := &limite{max: maximo}
		e = a.local.ferramenta(ctx, nil, b, diagnostico, nome, args...)
		saida = b.Bytes()
	} else {
		saida, e = a.rodarComDiagnostico(ctx, nil, maximo, diagnostico, append([]string{"exec", "-e", "LC_ALL=C", a.id, nome}, args...)...)
	}
	codigo := 0
	if e != nil {
		codigo = -1
		var falha *exec.ExitError
		if errors.As(e, &falha) {
			codigo = falha.ExitCode()
		}
	}
	c.avisar(fmt.Sprintf("%s · saída %d", nome, codigo))
	if strings.Contains(diagnostico.String(), "unsupported version") {
		return "", errors.New("formato do arquivo incompatível com o pg_restore disponível")
	}
	if e == nil && diagnostico.Len() > 0 {
		c.alerta("Aviso", nome+" emitiu diagnóstico adicional. Saída bruta suprimida por segurança.")
	}
	if e != nil {
		return "", errors.New("falha em " + nome + ". Confira ferramenta, versão e integridade do backup")
	}
	return string(saida), nil
}
func (c *coletor) versao(ctx context.Context, a ambiente, nome string) error {
	v, e := c.ferramenta(ctx, a, nome, 256, "--version")
	if e != nil {
		return e
	}
	m := regexp.MustCompile(`^[a-z_]+ \(PostgreSQL\) ([0-9.]+)`).FindStringSubmatch(v)
	if len(m) != 2 || !strings.HasPrefix(m[1], "18.") {
		return errors.New("versão da ferramenta PostgreSQL não confirmada")
	}
	c.Ferramenta += nome + " " + m[1] + " "
	return nil
}
func (c *coletor) arquivoTOC(ctx context.Context, f fonte, b Backup) error {
	if f.Formato == "directory" {
		c.avisar(fmt.Sprintf("toc.dat e %d arquivos auxiliares ou de dados", len(f.partes)-1))
	}
	return isolar(ctx, f.Bytes, func(a ambiente) error {
		if e := c.versao(ctx, a, "pg_restore"); e != nil {
			return e
		}
		c.avisar("Verificando assinatura e copiando para leitura isolada")
		soma, e := a.enviar(ctx, f, c.avisar)
		if e != nil || soma != b.SHA256 {
			return errors.New("backup alterado ou incompleto. Reimporte a origem")
		}
		c.avisar("Lendo pg_restore --list --verbose")
		const teto = 16 << 20
		lista, e := c.ferramenta(ctx, a, "pg_restore", teto, "--list", "--verbose", copia)
		if e != nil {
			return e
		}
		if len(lista) >= teto {
			lista = lista[:max(0, strings.LastIndexByte(lista, '\n'))]
			c.alerta("Aviso", "TOC parcial. A listagem excedeu 16 MiB.")
		}
		return c.toc(ctx, lista)
	})
}
func (c *coletor) toc(ctx context.Context, lista string) error {
	tipos := []string{"MATERIALIZED VIEW DATA", "MATERIALIZED VIEW", "SEQUENCE OWNED BY", "TABLE DATA", "SEQUENCE SET", "FK CONSTRAINT", "DEFAULT ACL", "TABLE ATTACH", "INDEX ATTACH", "DATABASE", "SCHEMA", "TABLE", "INDEX", "CONSTRAINT", "VIEW", "FUNCTION", "PROCEDURE", "TRIGGER", "SEQUENCE", "TYPE", "DOMAIN", "EXTENSION", "ACL", "COMMENT", "DEFAULT", "TABLESPACE", "RULE", "POLICY", "AGGREGATE"}
	ids := map[string]string{}
	anterior := -1
	banco := ""
	for linha := range strings.SplitSeq(lista, "\n") {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if c.interrompido {
			break
		}
		if len(linha) > 8192 || !utf8.ValidString(linha) {
			c.NaoSuportados++
			anterior = -1
			c.alerta("Aviso", "Entrada extensa ou fora de UTF-8 omitida.")
			continue
		}
		if strings.HasPrefix(linha, ";") {
			cab := strings.TrimSpace(linha[1:])
			if strings.HasPrefix(cab, "dbname:") {
				banco = strings.TrimSpace(cab[7:])
			}
			if anterior >= 0 && strings.HasPrefix(cab, "depends on:") {
				for _, id := range strings.Fields(cab[11:]) {
					if _, e := strconv.Atoi(id); e == nil {
						c.Objetos[anterior].Dependencias = append(c.Objetos[anterior].Dependencias, id)
						c.bytes += len(id) + 16
					}
				}
			}
			continue
		}
		anterior = -1
		id, corpo, ok := strings.Cut(linha, ";")
		if !ok {
			continue
		}
		if _, e := strconv.Atoi(id); e != nil {
			continue
		}
		campos := strings.Fields(corpo)
		if len(campos) < 4 {
			c.NaoSuportados++
			continue
		}
		campos = campos[2:]
		if campos[0] == "ENCODING" || campos[0] == "STDSTRINGS" || campos[0] == "SEARCHPATH" {
			continue
		}
		o := Entrada{DumpID: id, Banco: banco, Cobertura: "Partial"}
		for _, tipo := range tipos {
			partes := strings.Fields(tipo)
			if comeca(campos, partes...) {
				o.Tipo = tipo
				campos = campos[len(partes):]
				break
			}
		}
		if o.Tipo == "" || len(campos) < 2 {
			c.NaoSuportados++
			c.alerta("Aviso", "Entradas de TOC desconhecidas foram omitidas.")
			continue
		}
		if campos[0] != "-" {
			o.Esquema = campos[0]
		}
		campos = campos[1:]
		if len(campos) > 1 && !strings.HasSuffix(linha, " ") {
			o.Owner = campos[len(campos)-1]
			campos = campos[:len(campos)-1]
		}
		o.Nome = strings.Join(campos, " ")
		if len(campos) > 1 {
			o.Observacao = "Rótulo composto da TOC. Confira os limites do nome, schema e proprietário."
		}
		if o.Tipo == "DATABASE" {
			o.Banco = ""
		}
		anterior = c.adicionar(o)
		if anterior >= 0 {
			ids[id] = c.Objetos[anterior].ID
		}
	}
	for i := range c.Objetos {
		o := &c.Objetos[i]
		for j, d := range o.Dependencias {
			if alvo, ok := ids[d]; ok {
				o.Dependencias[j] = alvo
			} else {
				o.Dependencias[j] = "TOC:" + d
				o.Observacao = "Dependência fora da seleção da TOC"
			}
		}
	}
	c.alerta("Informação", "A TOC descreve entradas do arquivo, inclusive dados e ACLs. Nomes com espaços são ambíguos. Definições, colunas e vínculos ausentes não são deduzidos.")
	if len(c.Objetos) == 0 {
		c.alerta("Aviso", "Nenhuma entrada reconhecida na listagem.")
	}
	return nil
}
