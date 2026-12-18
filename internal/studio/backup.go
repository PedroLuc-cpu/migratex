// Package studio prepara backups PostgreSQL para análise isolada.
package studio

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Backup struct {
	Categoria, Gerador, VersaoGerador, Evidencia, Diagnostico string
	Arquivos                                                  int
	Nome, Formato, SGBD, Versao, SHA256, Validacao            string
	Bytes                                                     int64
	Importado                                                 time.Time
}
type parte struct {
	nome    string
	tamanho int64
}
type fonte struct {
	Backup
	fisico marcasFisicas
	raiz   string
	partes []parte
}

func identificar(ctx context.Context, caminho string) (fonte, error) {
	f := fonte{Backup: Backup{Nome: filepath.Base(caminho), Importado: time.Now().UTC(), Validacao: "Unsupported"}, raiz: filepath.Dir(caminho)}
	info, e := os.Lstat(caminho)
	if e != nil || info.Mode()&os.ModeSymlink != 0 {
		return f, errors.New("selecione um backup local acessível sem links")
	}
	cabecalho := caminho
	if info.IsDir() {
		f.raiz = caminho
		if _, err := os.Lstat(filepath.Join(caminho, "PG_VERSION")); err == nil {
			return identificarCluster(ctx, f)
		}
		cabecalho = filepath.Join(caminho, "toc.dat")
		itens, e := os.ReadDir(caminho)
		if e != nil {
			return f, errors.New("diretório inacessível")
		}
		permitido := regexp.MustCompile(`^(toc\.dat|[0-9]+\.dat|blob_[0-9]+\.dat|blobs(_[0-9]+)?\.toc)(\.(gz|lz4|zst))?$`)
		if len(itens) > 500000 {
			return f, errors.New("limite de arquivos excedido")
		}
		for _, item := range itens {
			if ctx.Err() != nil {
				return f, ctx.Err()
			}
			i, e := item.Info()
			if e != nil || !i.Mode().IsRegular() || !permitido.MatchString(item.Name()) {
				return f, errors.New("diretório contém entradas estranhas ao pg_dump")
			}
			f.partes = append(f.partes, parte{item.Name(), i.Size()})
			f.Bytes += i.Size()
		}
	} else if info.Mode().IsRegular() {
		f.partes = []parte{{info.Name(), info.Size()}}
		f.Bytes = info.Size()
	} else {
		return f, errors.New("selecione um arquivo regular ou diretório pg_dump")
	}
	arquivo, e := os.Open(cabecalho)
	if e != nil {
		return f, errors.New("backup ou toc.dat inacessível")
	}
	b, e := io.ReadAll(io.LimitReader(arquivo, 65536))
	if errors.Join(e, arquivo.Close()) != nil {
		return f, errors.New("falha ao ler o cabeçalho")
	}
	texto := strings.ReplaceAll(strings.TrimPrefix(string(b), "\ufeff"), "\r\n", "\n")
	switch {
	case info.IsDir() && bytes.HasPrefix(b, []byte("PGDMP")):
		f.Formato = "directory"
	case info.IsDir():
		return f, errors.New("toc.dat incompatível")
	case bytes.HasPrefix(b, []byte("PGDMP")):
		f.Formato = "custom"
	case bytes.HasPrefix(b, []byte("toc.dat\x00")):
		h, e := tar.NewReader(bytes.NewReader(b)).Next()
		if e != nil || h.Name != "toc.dat" || h.Typeflag != tar.TypeReg || len(b) < 517 || !bytes.HasPrefix(b[512:], []byte("PGDMP")) {
			return f, errors.New("arquivo tar PostgreSQL inválido")
		}
		f.Categoria = "Lógico"
		f.Gerador = "pg_dump"
		f.Formato = "tar"
		return identificarTar(ctx, f)
	case strings.HasPrefix(texto, "--\n-- PostgreSQL database dump\n"):
		f.Formato = "SQL"
	case strings.HasPrefix(texto, "--\n-- PostgreSQL database cluster dump\n"):
		f.Formato = "SQL Cluster"
		f.Categoria = "Global"
		f.Gerador = "pg_dumpall"
	default:
		if _, err := tar.NewReader(bytes.NewReader(b)).Next(); err == nil {
			return identificarTar(ctx, f)
		}
		return f, errors.New("formato não reconhecido. Selecione uma saída do pg_dump, pg_dumpall ou uma cópia física sem compressão")
	}
	if f.Categoria == "" {
		f.Categoria = "Lógico"
		f.Gerador = "pg_dump"
	}
	if f.Formato == "SQL" || f.Formato == "SQL Cluster" {
		f.lerVersoes([]byte(texto), "Cabeçalho SQL")
	}
	f.Arquivos = len(f.partes)
	f.SGBD = "PostgreSQL"
	f.Validacao = "Invalid"
	return f, nil
}
func (b *Backup) lerVersoes(dados []byte, origem string) {
	for i, linha := range bytes.SplitN(dados, []byte("\n"), 32) {
		if i == 31 {
			break
		}
		linha = bytes.TrimSpace(linha)
		if len(linha) == 0 || bytes.HasPrefix(linha, []byte("\\restrict ")) {
			continue
		}
		if !bytes.HasPrefix(linha, []byte("--")) && !bytes.HasPrefix(linha, []byte(";")) {
			break
		}
		campos := strings.Fields(strings.TrimLeft(string(linha), ";- \t"))
		if len(campos) < 5 || campos[0] != "Dumped" || strings.TrimSuffix(campos[3], ":") != "version" || !regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,6}){0,2}$`).MatchString(campos[4]) {
			continue
		}
		if campos[1] == "from" && campos[2] == "database" && b.Categoria != "Global" {
			b.Versao = campos[4]
			b.Evidencia = origem
		}
		if campos[1] == "by" && campos[2] == b.Gerador {
			b.VersaoGerador = campos[4]
		}
	}
}

type progresso struct {
	ctx                  context.Context
	feito, total, ultimo int64
	avisar               func(string)
}

func (p *progresso) Write(b []byte) (int, error) {
	if p.ctx.Err() != nil {
		return 0, p.ctx.Err()
	}
	p.feito += int64(len(b))
	if p.total > 0 && p.feito*10/p.total > p.ultimo {
		p.ultimo = p.feito * 10 / p.total
		p.avisar(fmt.Sprintf("%d de %d bytes lidos", p.feito, p.total))
	}
	return len(b), nil
}

// Para diretórios o manifesto inclui o nome e o tamanho antes dos bytes de cada parte.
func (f fonte) copiar(ctx context.Context, w io.Writer, avisar func(string)) (string, error) {
	return f.transmitirBackup(ctx, w, nil, avisar)
}
func (f fonte) copiarLocal(ctx context.Context, base string, avisar func(string)) (string, error) {
	local, e := os.OpenRoot(base)
	if e != nil {
		return "", errors.New("diretório de trabalho indisponível")
	}
	defer local.Close()
	return f.transmitirBackup(ctx, io.Discard, local, avisar)
}
func (f fonte) transmitirBackup(ctx context.Context, w io.Writer, local *os.Root, avisar func(string)) (string, error) {
	raiz, e := os.OpenRoot(f.raiz)
	if e != nil {
		return "", errors.New("pasta de origem indisponível")
	}
	defer raiz.Close()
	h := sha256.New()
	p := &progresso{ctx: ctx, total: f.Bytes, avisar: avisar}
	pacote := tar.NewWriter(w)
	for _, item := range f.partes {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		nome := "backup"
		if f.Formato == "directory" || f.Formato == "PGDATA" {
			nome = "backup/" + filepath.ToSlash(item.nome)
			fmt.Fprintf(h, "%s:%d:", item.nome, item.tamanho)
		}
		if local == nil {
			if e = pacote.WriteHeader(&tar.Header{Name: nome, Size: item.tamanho, Mode: 0600}); e != nil {
				return "", e
			}
		}
		info, e := raiz.Lstat(item.nome)
		if e != nil || !info.Mode().IsRegular() || info.Size() != item.tamanho {
			return "", errors.New("arquivo alterado durante a leitura")
		}
		a, e := raiz.Open(item.nome)
		if e != nil {
			return "", errors.New("arquivo indisponível")
		}
		if local == nil {
			_, e = io.Copy(io.MultiWriter(h, p, pacote), a)
		} else {
			if e = local.MkdirAll(filepath.Dir(nome), 0700); e == nil {
				var dst *os.File
				dst, e = local.OpenFile(nome, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if e == nil {
					_, e = io.Copy(io.MultiWriter(h, p, dst), a)
					e = errors.Join(e, dst.Close())
				}
			}
		}
		if e == nil && (f.Formato == "SQL" || f.Formato == "SQL Cluster") {
			fim := make([]byte, min(item.tamanho, 4096))
			if _, e = a.ReadAt(fim, item.tamanho-int64(len(fim))); e == nil && !terminoSQL(fim, f.Formato) {
				e = errors.New("marcador de término ausente")
			}
		}
		if errors.Join(e, a.Close()) != nil {
			return "", errors.New("leitura interrompida ou backup incompleto")
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), pacote.Close()
}
