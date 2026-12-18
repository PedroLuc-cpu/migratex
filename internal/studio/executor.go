package studio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// O fluxo não passa pelo disco do host nem é materializado em memória.
func transmitir(ctx context.Context, o, d ambiente, origem, destino []string) error {
	ctx, fim := context.WithCancel(ctx)
	defer fim()
	r, w := io.Pipe()
	defer r.Close()
	concluido := make(chan error, 1)
	go func() {
		err := o.processo(ctx, nil, w, io.Discard, append([]string{"exec", o.id}, origem...)...)
		w.CloseWithError(err)
		concluido <- err
	}()
	err := d.processo(ctx, r, io.Discard, io.Discard, append([]string{"exec", "-i", d.id}, destino...)...)
	r.CloseWithError(err)
	if err != nil {
		fim()
	}
	if errors.Join(err, <-concluido) != nil {
		return errors.New("falha no fluxo entre contêineres. Verifique as ferramentas e o espaço do destino")
	}
	return nil
}

func (a ambiente) imagemRetida(ctx context.Context) (string, error) {
	v, e := a.rodar(ctx, nil, 128, "inspect", "--type", "container", "--format", "{{.Image}}", a.id)
	id := strings.TrimSpace(string(v))
	if e != nil || !regexp.MustCompile("^sha256:[0-9a-f]{64}$").MatchString(id) {
		return "", errors.New("imagem do ambiente indisponível")
	}
	return id, nil
}

func etapa(ctx context.Context, a ambiente, avisar func(string), nome string, args ...string) error {
	avisar(nome)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	inicio := time.Now()
	var e error
	diagnostico := &limite{max: 16384}
	if a.local != nil {
		if len(args) < 3 || args[0] != "exec" || args[1] != a.id {
			return errors.New("etapa indisponível no modo nativo")
		}
		e = a.local.ferramenta(ctx, nil, io.Discard, diagnostico, args[2], args[3:]...)
	} else {
		_, e = a.rodarComDiagnostico(ctx, nil, 0, diagnostico, args...)
	}
	if e != nil {
		var saida *exec.ExitError
		if errors.As(e, &saida) {
			return fmt.Errorf("%s · código %d%s", nome, saida.ExitCode(), detalheRestauracao(diagnostico.Bytes()))
		}
		return errors.New(nome + " · processo indisponível")
	}
	avisar(fmt.Sprintf("Concluído · %s · %s", nome, time.Since(inicio).Round(time.Millisecond)))
	return ctx.Err()
}

func (par ParAmbientes) ExecutarPlano(ctx context.Context, p PlanoBackup, caminho string, b Backup, avisar func(string), reservar func() error) (erro error) {
	if p.Aprovado == nil || len(p.Bloqueios) > 0 || p.Origem != par.Origem.ID || p.Destino != par.Destino.ID || p.SHA256 != b.SHA256 || par.Origem.Container == par.Destino.Container {
		return errors.New("plano não autorizado para os ambientes")
	}
	o, ativo, e := par.Origem.localizar(ctx)
	if e != nil || !ativo {
		return errors.New("origem indisponível")
	}
	d, ativo, e := par.Destino.localizar(ctx)
	if e != nil || !ativo {
		return errors.New("destino indisponível")
	}
	perfil, e := par.Destino.perfil(ctx, "analise", par.VersaoDestino, true)
	if e != nil || perfil.Relacoes+perfil.Rotinas+perfil.Tipos+perfil.Operadores != 0 || perfil.Replica {
		return errors.New("não foi possível confirmar destino vazio e gravável")
	}
	f, e := identificar(ctx, caminho)
	if e != nil || f.Bytes != b.Bytes || f.Formato != p.Formato {
		return errors.New("backup alterado")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e = reservar(); e != nil {
		return e
	}
	// Encerrar o cliente Docker não interrompe necessariamente o processo remoto.
	defer func() {
		if erro == nil {
			return
		}
		limpeza, fim := context.WithTimeout(context.Background(), 30*time.Second)
		defer fim()
		avisar("Interrompendo destino parcial. Remova e recrie o destino antes de repetir.")
		if d.local != nil {
			erro = errors.Join(erro, d.local.parar())
			return
		}
		if _, e := d.rodar(limpeza, nil, 0, "stop", "-t", "5", d.id); e != nil {
			erro = errors.Join(erro, errors.New("confira a parada do ambiente de destino"))
		}
	}()
	avisar("Destino reservado exclusivamente. Não retomar a partir deste ponto.")
	banco := "analise"
	arquivo := d.pasta() + "/backup"
	switch p.Estrategia {
	case "plain", "archive":
		avisar("Copiando e conferindo SHA-256 no destino isolado")
		soma, e := d.enviar(ctx, f, avisar)
		if e != nil || soma != p.SHA256 {
			return errors.New("falha ao confirmar a cópia do backup")
		}
	case "redump":
		origem := "analise"
		if b.Formato == "PGDATA" {
			origem = "postgres"
		}
		if e = reexportar(ctx, o, d, origem, arquivo, avisar); e != nil {
			return e
		}
	case "preparar-oids":
		if e = prepararSemOids(ctx, o, d, f, p, avisar, nil); e != nil {
			return e
		}
	case "physical":
		banco = "postgres"
		if e = atualizarFisico(ctx, o, d, f, b, false, avisar); e != nil {
			return e
		}
	default:
		return errors.New("estratégia inválida")
	}
	if p.Estrategia == "plain" {
		e = etapa(ctx, d, avisar, "psql · restaurando SQL", "exec", d.id, "psql", "-X", "-h", "/tmp", "-d", banco, "-v", "ON_ERROR_STOP=1", "-f", arquivo)
	} else if p.Estrategia != "physical" {
		e = restaurarArquivo(ctx, d, banco, arquivo, avisar)
	}
	if e != nil {
		return e
	}
	if e = etapa(ctx, d, avisar, "Atualizando estatísticas", "exec", d.id, "vacuumdb", "-h", "/tmp", "--analyze-only", "-d", banco); e != nil {
		return e
	}
	if _, e = par.Destino.perfil(ctx, banco, par.VersaoDestino, true); e != nil {
		return fmt.Errorf("verificação operacional do destino: %w", e)
	}
	avisar("Servidor e catálogo acessíveis. Validação detalhada dos dados pendente.")
	return ctx.Err()
}

// Dumps antigos incluem CREATE SCHEMA public. O initdb já fornece esse schema.
// O cliente nativo também preserva comentários de sistema do destino.
func listaRestauracao(ctx context.Context, d ambiente, arquivo string, avisar func(string)) (string, error) {
	const limiteTOC = 64 << 20
	buf := &limite{max: limiteTOC + 1}
	err := d.executarFluxo(ctx, nil, buf, "pg_restore", "--list", arquivo)
	lista := buf.Bytes()
	if err != nil || len(lista) == 0 || len(lista) > limiteTOC {
		return "", errors.New("catálogo indisponível ou acima de 64 MiB")
	}
	if ajustarPublic(lista) {
		avisar("Schema public fornecido pelo destino. Omitida apenas sua criação no catálogo legado.")
	}
	caminho := d.pasta() + "/restauracao.list"
	if d.local != nil {
		// A extensão de sistema já vem instalada e pertence ao administrador.
		comentario := regexp.MustCompile(`^[0-9]+; [0-9]+ [0-9]+ COMMENT - (EXTENSION plpgsql|SCHEMA public)[ \r]*$`)
		for linha := range bytes.SplitSeq(lista, []byte{'\n'}) {
			if comentario.Match(linha) {
				linha[0] = ';'
				avisar("Comentário de sistema de public ou plpgsql preservado conforme a instalação.")
			}
		}
		caminho = filepath.Join(d.local.base, "restauracao.list")
		if os.WriteFile(caminho, lista, 0600) != nil {
			return "", errors.New("falha ao gravar lista local")
		}
	} else if _, err = d.rodar(ctx, bytes.NewReader(lista), 0, "exec", "-i", d.id, "tee", caminho); err != nil {
		return "", errors.New("falha ao preparar catálogo de restauração")
	}
	return "--use-list=" + caminho, nil
}
func ajustarPublic(lista []byte) bool {
	alterado := false
	padrao := regexp.MustCompile(`^[0-9]+; [0-9]+ [0-9]+ SCHEMA - public( [^ ]*)?$`)
	for linha := range bytes.SplitSeq(lista, []byte{'\n'}) {
		if padrao.Match(linha) {
			linha[0] = ';'
			alterado = true
		}
	}
	return alterado
}

func reexportar(ctx context.Context, o, d ambiente, origem, arquivo string, avisar func(string)) error {
	var e error
	avisar("pg_dump · exportando a origem em formato Custom")
	args := []string{"pg_dump", "-h", "/tmp", "-Fc", "--lock-wait-timeout=10s", origem}
	if d.local != nil {
		saida, err := os.OpenFile(arquivo, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return errors.New("falha ao preparar reexportação")
		}
		if errors.Join(o.executarFluxo(ctx, nil, saida, args...), saida.Close()) != nil {
			return errors.New("falha ao reexportar origem")
		}
	} else if e = transmitir(ctx, o, d, args, []string{"tee", arquivo}); e != nil {
		return e
	}
	avisar("pg_dump · cópia concluída")

	return nil
}
func restaurarArquivo(ctx context.Context, d ambiente, banco, arquivo string, avisar func(string)) error {
	var e error
	if e = etapa(ctx, d, avisar, "pg_restore · conferindo conteúdo", "exec", d.id, "pg_restore", "--file=/dev/null", arquivo); e != nil {
		return e
	}
	opcoes, err := listaRestauracao(ctx, d, arquivo, avisar)
	if err != nil {
		return err
	}
	e = etapa(ctx, d, avisar, "pg_restore · restaurando sem proprietários e ACLs", "exec", d.id, "pg_restore", "-h", "/tmp", "-d", banco, "--exit-on-error", "--no-owner", "--no-privileges", opcoes, arquivo)
	return e
}

// Somente categorias conhecidas e o ID numérico da entrada podem sair do processo.
func detalheRestauracao(dados []byte) string {
	texto := ""
	if m := regexp.MustCompile(`(?i)TOC entry ([0-9]{1,10})\b`).FindSubmatch(dados); m != nil {
		texto = " · entrada " + string(m[1]) + " do catálogo"
	}
	for _, tipo := range [][2]string{{"permission denied", "permissão insuficiente"}, {"must be owner", "proprietário incompatível"}, {"syntax error", "sintaxe incompatível"}, {"does not exist", "dependência ausente"}, {"already exists", "objeto já existente"}, {"could not open extension", "extensão indisponível"}, {"violates", "violação de restrição"}, {"No space left", "espaço insuficiente"}} {
		if bytes.Contains(dados, []byte(tipo[0])) {
			return texto + " · " + tipo[1]
		}
	}
	return texto
}
