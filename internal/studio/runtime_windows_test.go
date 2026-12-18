package studio

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRuntimeWindows(t *testing.T) { testarRuntime(t, false) }
func TestPreparacaoOidsWindows(t *testing.T) {
	for _, serie := range []string{"17", "18"} {
		t.Run(serie, func(t *testing.T) { t.Parallel(); testarRuntime(t, true) })
	}
}
func testarRuntime(t *testing.T, legado bool) {
	pasta := os.Getenv("MIGRATEX_ZIPS")
	if pasta == "" {
		t.Skip("informe MIGRATEX_ZIPS com os ZIPs oficiais")
	}
	raiz := t.TempDir()
	bloco, _ := aes.NewCipher(make([]byte, 32))
	c, _ := cipher.NewGCMWithRandomNonce(bloco)
	ctx := ComRuntime(t.Context(), raiz, c)
	defer EncerrarRuntime(ctx)
	avisar := func(m string) { t.Log(m) }
	criar := func(serie string) Referencia {
		r := Referencia{ID: rand.Text()}
		v, e := Preparar(ctx, "destino", serie, "", Backup{}, avisar, Retencao{r.ID, func(id string) error { r.Container = id; return nil }})
		if e != nil {
			t.Fatal(e)
		}
		t.Log(v)
		return r
	}
	series := []string{"9.3", "18"}
	if legado && strings.HasSuffix(t.Name(), "/17") {
		series = append(series, "17")
	}
	for _, s := range series {
		p, _ := pacoteSerie(s)
		if e := InstalarRuntime(ctx, s, filepath.Join(pasta, "mxpg-"+p.Versao+".zip"), avisar); e != nil {
			t.Fatal(e)
		}
		if s == "18" && !legado {
			r := criar(s)
			for _, acao := range []string{"estado", "parar", "iniciar", "remover"} {
				if _, e := r.Controlar(ctx, acao); e != nil {
					t.Fatal(e)
				}
			}
		}
	}
	caminho := filepath.Join(raiz, "legado.sql")
	if legado {
		caminho = filepath.Join(raiz, "legado.dump")
		e := gerente(ctx).preparar(ctx, "9.3", 1, func(a ambiente) error {
			if err := a.inicializar(ctx); err != nil {
				return err
			}
			if _, err := a.executar(ctx, "psql", "-XqAt", "-d", "analise", "-v", "ON_ERROR_STOP=1", "-c", `CREATE TABLE "Dados x"(id int primary key) WITH OIDS; INSERT INTO "Dados x" VALUES (7); DO $x$ BEGIN FOR i IN 1..22 LOOP EXECUTE 'CREATE TABLE teste'||i||'(n int) WITH OIDS'; END LOOP; END $x$;`); err != nil {
				return err
			}
			arq, err := os.Create(caminho)
			if err != nil {
				return err
			}
			defer arq.Close()
			return a.executarFluxo(ctx, nil, arq, "pg_dump", "-Fc", "analise")
		})
		if e != nil {
			t.Fatal(e)
		}
	} else if e := os.WriteFile(caminho, []byte("--\n-- PostgreSQL database dump\n--\nCREATE TABLE legado(id int primary key); INSERT INTO legado VALUES(7);\n-- PostgreSQL database dump complete\n"), 0600); e != nil {
		t.Fatal(e)
	}
	b, e := Importar(ctx, caminho, avisar)
	if e != nil {
		t.Fatal(e)
	}
	o := Referencia{ID: rand.Text()}
	vo, e := Preparar(ctx, "origem", "9.3", caminho, b, avisar, Retencao{o.ID, func(id string) error { o.Container = id; return nil }})
	if e != nil {
		t.Fatal(e)
	}
	alvo, versao := "18", "18.7"
	if legado && strings.HasSuffix(t.Name(), "/17") {
		alvo, versao = "17", "17.12"
	}
	d := criar(alvo)
	par := ParAmbientes{o, d, vo, versao}
	r, e := par.Comparar(ctx, b, Analise{}, avisar)
	if e != nil {
		t.Fatal(e)
	}
	if legado {
		if r.Estrategia.Automatica != "preparar-oids" || len(r.Estrategia.Correcao.Tabelas) != 23 {
			t.Fatal(r.Estrategia)
		}
	} else {
		r.Estrategia.Escolha = "redump"
	}
	p, e := par.Simular(ctx, caminho, b, r, avisar)
	if e != nil {
		t.Fatal(e)
	}
	if legado {
		p.ID = "ensaio"
		if len(p.Simulacao) < 3 {
			t.Fatal(p.Simulacao)
		}
		novo, err := par.RevalidarPlano(ctx, caminho, b, r, avisar, p)
		if err != nil || !slices.Equal(novo.Simulacao, p.Simulacao) {
			t.Fatal("revalidação", err)
		}
	}
	agora := time.Now()
	p.Aprovado = &agora
	if e = par.ExecutarPlano(ctx, p, caminho, b, avisar, func() error { return nil }); e != nil {
		t.Fatal(e)
	}
	cfr, e := par.ValidarResultado(ctx, p, avisar)
	if e != nil || cfr.Estado == "Failed" || cfr.RegistrosDestino != 1 {
		t.Fatal(cfr, e)
	}
	if e = d.ExportarResultado(ctx, "analise", filepath.Join(raiz, "novo.dump"), avisar); e != nil {
		t.Fatal(e)
	}
	if legado {
		original, err := o.perfil(ctx, "analise", vo, false)
		if err != nil || len(original.Oids) != 23 {
			t.Fatal("origem alterada", err)
		}
		return
	}
	for _, s := range []string{"17", "19"} {
		p, _ := pacoteSerie(s)
		if e := InstalarRuntime(ctx, s, filepath.Join(pasta, "mxpg-"+p.Versao+".zip"), avisar); e != nil {
			t.Fatal(e)
		}
	}
}
