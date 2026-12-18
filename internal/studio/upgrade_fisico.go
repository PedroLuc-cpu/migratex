package studio

import (
	"context"
	"errors"
	"strings"
)

// A cópia de trabalho é reconstruída a partir do arquivo e encerrada de forma
// limpa. O PostgreSQL de origem retido continua em execução, sem montagens.
func atualizarFisico(ctx context.Context, o, d ambiente, f fonte, b Backup, simular bool, avisar func(string)) error {
	if b.Formato != "PGDATA" || b.Versao != o.serie || !(o.serie == "17" || o.serie == "18") || !(d.serie == "18" || d.serie == "19") || d.serie <= o.serie {
		return errors.New("par físico não suportado")
	}
	img, e := o.imagemRetida(ctx)
	if e != nil {
		return e
	}
	trabalho := d.pasta() + "/upgrade"
	novo := d.pasta() + "/analise"
	if _, e = d.executar(ctx, "mkdir", "-m", "700", trabalho); e != nil {
		return errors.New("diretório de trabalho indisponível")
	}
	e = isolarImagem(ctx, b.Bytes, func(a ambiente) error {
		soma, e := a.enviar(ctx, f, avisar)
		if e != nil || soma != b.SHA256 {
			return errors.New("cópia física divergente")
		}
		if e = a.recuperarBase(ctx, f, avisar); e != nil {
			return e
		}
		if e = etapa(ctx, a, avisar, "Parando cópia de trabalho", "exec", a.id, "pg_ctl", "-D", a.pasta()+"/analise", "-w", "stop"); e != nil {
			return e
		}
		avisar("Transferindo cópia offline e binários antigos em isolamento")
		return transmitir(ctx, a, d, []string{"tar", "-C", "/", "-cf", "-", "usr/lib/postgresql/" + o.serie, "usr/share/postgresql/" + o.serie, strings.TrimPrefix(a.pasta(), "/") + "/analise"}, []string{"tar", "--no-same-owner", "-C", trabalho, "-xf", "-"})
	}, img, o.serie)
	if e != nil {
		return e
	}
	if !simular {
		if e = etapa(ctx, d, avisar, "Parando destino vazio", "exec", d.id, "pg_ctl", "-D", novo, "-w", "stop"); e != nil {
			return e
		}
		if _, e = d.executar(ctx, "mv", "-T", novo, trabalho+"/vazio"); e != nil {
			return errors.New("não foi possível preservar o destino vazio")
		}
	}
	antigo := trabalho + o.pasta() + "/analise"
	controle, e := d.executar(ctx, trabalho+"/usr/lib/postgresql/"+o.serie+"/bin/pg_controldata", antigo)
	if e != nil {
		return errors.New("pg_controldata da origem incompatível com a imagem de destino")
	}
	args := []string{"exec", d.id, "initdb", "-D", novo, "--auth-host=reject", "--auth-local=trust", "--locale=C", "-E", "UTF8"}
	for _, linha := range strings.Split(string(controle), "\n") {
		if strings.HasPrefix(linha, "Data page checksum version:") && strings.TrimSpace(strings.SplitN(linha, ":", 2)[1]) == "0" {
			args = append(args, "--no-data-checksums")
		}
	}
	if e = etapa(ctx, d, avisar, "Inicializando cluster de destino", args...); e != nil {
		return e
	}
	cmd := []string{"exec", "-w", trabalho, d.id, "pg_upgrade", "-b", trabalho + "/usr/lib/postgresql/" + o.serie + "/bin", "-B", "/usr/lib/postgresql/" + d.serie + "/bin", "-d", antigo, "-D", novo, "--socketdir=/tmp"}
	if e = etapa(ctx, d, avisar, "pg_upgrade --check", append(cmd, "--check")...); e != nil {
		return e
	}
	if simular {
		return nil
	}
	if e = etapa(ctx, d, avisar, "pg_upgrade · modo cópia", cmd...); e != nil {
		return e
	}
	return etapa(ctx, d, avisar, "Iniciando cluster atualizado", "exec", d.id, "pg_ctl", "-D", novo, "-l", d.pasta()+"/servidor.log", "-o", "-k /tmp -c listen_addresses=''", "-w", "start")
}
