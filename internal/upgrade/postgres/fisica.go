package postgres

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"

	"strings"
	"time"

	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
)

func ambienteFisico(ctx context.Context, pasta string, o, d acesso, p u.Plano) []u.Verificacao {
	local := runtime.GOOS == "linux" && os.Geteuid() != 0 && o.Dados != d.Dados && o.porta != d.porta && o.usuario == d.usuario && o.banco == "postgres" && d.banco == "postgres"
	caminhoSeguro := regexp.MustCompile("^/[a-zA-Z0-9_/.-]+$")
	for _, dir := range []string{pasta, o.Binarios, d.Binarios, o.Dados, d.Dados} {
		real, erro := filepath.EvalSymlinks(dir)
		if erro != nil || real != dir || !caminhoSeguro.MatchString(dir) || dir == "/" {
			local = false
		}
	}
	if !local {
		return []u.Verificacao{avaliar("Ambiente físico", false, u.Manual, "execute localmente como dono não root no Linux, com portas distintas e caminhos absolutos sem links")}
	}
	for _, dir := range []string{o.Dados, d.Dados} {
		for _, outro := range []string{pasta, o.Binarios, d.Binarios, o.Dados, d.Dados} {
			if strings.HasPrefix(outro+"/", dir+"/") && outro != dir || outro == pasta && pasta == dir {
				return []u.Verificacao{avaliar("Diretórios", false, u.Incompativel, "separe os volumes de trabalho dos dados")}
			}
		}
	}
	espaco, erro := livre(d.Dados)
	lista := []u.Verificacao{avaliar("Espaço de cópia", erro == nil && espaco > 2*p.EspacoEstimado, u.Manual, "libere espaço para backup e cópia física"),
		{Item: "Modo físico", Resultado: u.Aviso, Detalhe: "somente cópia; hard links desativados. pg_upgrade --check exige clusters parados e pode interromper o procedimento."}}
	for _, par := range []struct {
		b    acesso
		info u.Banco
	}{{o, p.Origem}, {d, p.Destino}} {
		b := par.b
		id := par.info.Cluster
		ok := b.host == "127.0.0.1" || b.host == "::1"
		saida, erro := processo(ctx, pasta, b.Binarios, "pg_controldata", nil, nil, b.Dados)
		ok = ok && erro == nil && strings.Contains(saida, id)
		pid, erro := os.ReadFile(filepath.Join(b.Dados, "postmaster.pid"))
		linhas := strings.Split(string(pid), "\n")
		ok = ok && erro == nil && len(linhas) >= 4 && linhas[1] == b.Dados && linhas[3] == b.porta
		if ok {
			c, erro := b.conectar(ctx)
			if erro != nil {
				ok = false
			} else {
				var corresponde bool
				erro = c.QueryRow(ctx, `SELECT current_setting('data_directory')=$1 AND current_setting('port')=$2 AND NOT EXISTS(SELECT FROM pg_replication_slots) AND NOT EXISTS(SELECT FROM pg_prepared_xacts)`, b.Dados, b.porta).Scan(&corresponde)
				ok = erro == nil && corresponde
				fechar(c)
			}
		}
		lista = append(lista, avaliar("Diretório "+par.info.Alias+" "+b.Dados, ok, u.Incompativel, "confira cluster local, PID, porta, slots e transações preparadas"))
	}
	return lista
}

func (f fisica) Executar(ctx context.Context, e *u.Execucao) error {
	op := &e.Operacao
	p := op.Plano
	o, erro := f.acesso(p.Origem.Alias)
	if erro != nil {
		return erro
	}
	d, erro := f.acesso(p.Destino.Alias)
	if erro != nil {
		return erro
	}
	base := filepath.Join(e.Pasta, "base")
	op.Backup = u.Backup{Arquivo: base, Formato: "plain", Criado: time.Now().UTC()}
	rodar := func(nome string, impacto bool, bin, programa string, b *acesso, args ...string) error {
		return e.Etapa(ctx, nome, impacto, func() error {
			_, erro := processo(ctx, e.Pasta, bin, programa, b, op, args...)
			return erro
		})
	}
	if erro := rodar("Criar backup", false, o.Binarios, "pg_basebackup", &o, "-w", "-Fp", "-X", "stream", "-D", base); erro != nil {
		return erro
	}
	if erro := e.Etapa(ctx, "Verificar backup", false, func() error {
		if _, erro := processo(ctx, e.Pasta, o.Binarios, "pg_verifybackup", nil, op, base); erro != nil {
			return erro
		}
		soma, erro := assinaturaArquivo(filepath.Join(base, "backup_manifest"))
		if erro != nil {
			return erro
		}
		op.Backup.SHA256 = soma
		if erro := filepath.Walk(base, func(_ string, info os.FileInfo, erro error) error {
			if erro == nil {
				op.Backup.Bytes += info.Size()
			}
			return erro
		}); erro != nil {
			return erro
		}
		op.Backup.Verificado = true
		return nil
	}); erro != nil {
		return erro
	}
	if erro := f.conferirBanco(ctx, p.Origem); erro != nil {
		return erro
	}
	if erro := f.semConsultas().conferirBanco(ctx, p.Destino); erro != nil {
		return erro
	}
	for _, v := range ambienteFisico(ctx, e.Pasta, o, d, p) {
		if v.Resultado != u.Compativel && v.Resultado != u.Aviso {
			return fmt.Errorf("ambiente físico mudou: %s", v.Item)
		}
	}
	for _, b := range []acesso{o, d} {
		c, erro := b.conectar(ctx)
		if erro != nil {
			return erro
		}
		var clientes int
		erro = c.QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE backend_type='client backend' AND pid<>pg_backend_pid()").Scan(&clientes)
		fechar(c)
		if erro != nil || clientes != 0 {
			return fmt.Errorf("confirme acesso exclusivo aos dois clusters")
		}
	}
	if erro := rodar("Parar destino", true, d.Binarios, "pg_ctl", nil, "-D", d.Dados, "-m", "fast", "-w", "stop"); erro != nil {
		return erro
	}
	if erro := rodar("Parar origem", true, o.Binarios, "pg_ctl", nil, "-D", o.Dados, "-m", "fast", "-w", "stop"); erro != nil {
		return erro
	}
	args := []string{"-b", o.Binarios, "-B", d.Binarios, "-d", o.Dados, "-D", d.Dados, "-p", o.porta, "-P", d.porta, "-U", o.usuario, "--socketdir", e.Pasta}
	if erro := rodar("Verificar clusters", true, d.Binarios, "pg_upgrade", nil, append(args, "--check")...); erro != nil {
		return erro
	}
	if erro := rodar("Atualizar cluster", true, d.Binarios, "pg_upgrade", nil, args...); erro != nil {
		return erro
	}
	if erro := rodar("Iniciar destino", true, d.Binarios, "pg_ctl", nil, "-D", d.Dados, "-l", filepath.Join(e.Pasta, "servidor.log"), "-w", "start"); erro != nil {
		return erro
	}
	if scripts, erro := filepath.Glob(filepath.Join(e.Pasta, "*.sql")); erro != nil || len(scripts) > 0 {
		return fmt.Errorf("revise os scripts SQL gerados pelo pg_upgrade antes de atualizar estatísticas e validar")
	}
	return rodar("Atualizar estatísticas", true, d.Binarios, "vacuumdb", &d, "-w", "--all", "--analyze-in-stages")
}
