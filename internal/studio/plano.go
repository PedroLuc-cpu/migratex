package studio

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
)

type PlanoBackup struct {
	Oids                                                                                                                           []string
	ID, Relatorio, Workspace, Nome, Formato, SHA256, Origem, Destino, VersaoOrigem, VersaoDestino, Estrategia, Titulo, Preferencia string
	Criado                                                                                                                         time.Time
	Aprovado                                                                                                                       *time.Time
	BytesBackup, BytesBanco, Necessario, Livre                                                                                     int64
	Etapas, Simulacao, Riscos, Bloqueios                                                                                           []string
	Recuperacao                                                                                                                    string
}

func montarPlano(b Backup, r RelatorioRiscos, banco, livre int64) (PlanoBackup, error) {
	var p PlanoBackup
	rec := r.Estrategia
	if rec == nil || (r.Estado == string(u.Incompativel) && rec.Automatica != "preparar-oids") || len(r.Verificacoes) == 0 || b.SHA256 == "" || b.SHA256 != r.SHA256 || b.Formato != rec.Formato {
		return p, errors.New("refaça a análise de compatibilidade")
	}
	codigo := rec.Escolha
	if codigo == "" || codigo == "auto" {
		codigo = rec.Automatica
	}
	if err := rec.Selecionar(codigo); err != nil {
		return p, err
	}
	if banco <= 0 || b.Bytes <= 0 || livre < 0 || max(banco, b.Bytes) > 1<<60 {
		return p, errors.New("medidas de armazenamento inválidas")
	}
	p = PlanoBackup{Workspace: r.Workspace, Nome: b.Nome, Formato: b.Formato, SHA256: b.SHA256, Origem: r.Origem, Destino: r.Destino, VersaoOrigem: rec.Origem, VersaoDestino: rec.Destino, Estrategia: codigo, Preferencia: rec.Escolha, BytesBackup: b.Bytes, BytesBanco: banco, Livre: livre, Necessario: 2*max(banco, b.Bytes) + (256 << 20), Bloqueios: []string{}, Riscos: []string{"O backup pode executar código. Confirme a procedência e mantenha uma cópia independente."}, Recuperacao: "Preservar o arquivo e a origem. Em caso de falha, isolar o destino parcial, revisar os registros e recriar o destino somente após confirmação. Sem reversão automática."}
	for _, a := range rec.Alternativas {
		if a.Codigo == codigo {
			p.Titulo = a.Titulo
		}
	}
	for _, v := range r.Verificacoes {
		if codigo == "preparar-oids" && v.Item == "WITH OIDS" && v.Resultado == u.Incompativel && rec.Correcao != nil && len(rec.Correcao.Dependencias) == 0 {
			p.Oids = rec.Correcao.Tabelas
			p.Riscos = append(p.Riscos, "Os OIDs de sistema serão descartados. A preservação dos identificadores no backup não está comprovada. Não use se a aplicação depender deles.")
			continue
		}
		switch v.Resultado {
		case u.Compativel:
		case u.Aviso, u.Manual:
			p.Riscos = append(p.Riscos, v.Item+" · "+v.Detalhe)
		default:
			return PlanoBackup{}, errors.New("verificação impeditiva ou incompleta")
		}
	}
	p.Etapas = []string{"Revalidar backup, ambientes, ferramentas e espaço. Confirmar destino vazio."}
	switch codigo {
	case "plain":
		p.Etapas = append(p.Etapas, "Revisar comandos do script e restaurar com psql sem configuração local, interrompendo no primeiro erro.")
	case "archive":
		p.Etapas = append(p.Etapas, "Manter o schema public inicial. Omitir proprietários e ACLs. Restaurar o arquivo com pg_restore e interromper no primeiro erro.")
	case "preparar-oids":
		if len(p.Oids) == 0 {
			return PlanoBackup{}, errors.New("lista de tabelas ausente")
		}
		p.Necessario += 2 * banco
		p.Etapas = append(p.Etapas, "Restaurar outra cópia, verificar dependências e aplicar SET WITHOUT OIDS em transação apenas nessa cópia.")
		fallthrough
	case "redump":
		p.Necessario += banco
		p.Etapas = append(p.Etapas, "Exportar a cópia isolada com pg_dump em formato Custom.", "Verificar o arquivo. Restaurar com pg_restore mantendo public, sem proprietários e ACLs.")
		p.Riscos = append(p.Riscos, "A cópia restaurada pode diferir do arquivo original em papéis, privilégios e configurações.")
	case "physical":
		p.Necessario += banco + (512 << 20)
		p.Bloqueios = append(p.Bloqueios, "pg_upgrade --check pendente")
		p.Etapas = append(p.Etapas, "Preparar acesso conjunto às cópias e aos binários. Conferir bibliotecas e executar pg_upgrade --check.", "Programar indisponibilidade e usar pg_upgrade em modo cópia, preservando o cluster antigo.")
	default:
		return PlanoBackup{}, errors.New("estratégia desconhecida")
	}
	if livre < p.Necessario {
		p.Bloqueios = append(p.Bloqueios, "Espaço livre inferior à reserva estimada no volume do destino.")
	}
	p.Etapas = append(p.Etapas, "Atualizar estatísticas e revisar extensões conforme orientação da versão.", "Validar objetos, registros, sequências, restrições e permissões. Registrar divergências antes de liberar o destino.")
	return p, nil
}

func (par ParAmbientes) Simular(ctx context.Context, caminho string, b Backup, r RelatorioRiscos, avisar func(string)) (PlanoBackup, error) {
	return par.verificarPlano(ctx, caminho, b, r, avisar, nil)
}

// A aprovação e a execução revalidam arquivo, plano, recursos e ambientes.
// Reutilizamos somente o resultado do ensaio já salvo no plano autenticado.
func (par ParAmbientes) RevalidarPlano(ctx context.Context, caminho string, b Backup, r RelatorioRiscos, avisar func(string), anterior PlanoBackup) (PlanoBackup, error) {
	return par.verificarPlano(ctx, caminho, b, r, avisar, &anterior)
}
func (par ParAmbientes) verificarPlano(ctx context.Context, caminho string, b Backup, r RelatorioRiscos, avisar func(string), anterior *PlanoBackup) (PlanoBackup, error) {
	var vazio PlanoBackup
	avisar("Conferindo assinatura do backup original")
	f, e := identificar(ctx, caminho)
	if e != nil || f.Formato != b.Formato || f.Bytes != b.Bytes {
		return vazio, errors.New("backup indisponível ou alterado")
	}
	soma, e := f.copiar(ctx, io.Discard, avisar)
	if e != nil || soma != b.SHA256 {
		return vazio, errors.New("não foi possível confirmar o SHA-256 do backup")
	}
	avisar("Medindo banco de origem e volume de destino")
	o, ativo, e := par.Origem.localizar(ctx)
	if e != nil || !ativo {
		return vazio, errors.New("origem indisponível")
	}
	d, ativo, e := par.Destino.localizar(ctx)
	if e != nil || !ativo {
		return vazio, errors.New("destino indisponível")
	}
	banco := "analise"
	if b.Formato == "PGDATA" {
		banco = "postgres"
	}
	saida, e := o.executar(ctx, "psql", "-XqAt", "-h", "/tmp", "-d", banco, "-v", "ON_ERROR_STOP=1", "-c", "BEGIN READ ONLY; SET LOCAL statement_timeout=20000; SELECT pg_catalog.pg_database_size(pg_catalog.current_database())")
	tamanho, err := strconv.ParseInt(strings.TrimSpace(string(saida)), 10, 64)
	if e != nil || err != nil {
		return vazio, errors.New("não foi possível medir a origem")
	}
	livre, e := d.espaco(ctx)
	if e != nil {
		return vazio, errors.New("espaço livre desconhecido")
	}
	p, e := montarPlano(b, r, tamanho, livre)
	if e != nil {
		return vazio, e
	}
	p.Simulacao = []string{"Arquivo e SHA-256 conferidos. Ambientes, catálogos e versões das ferramentas revalidados.", "Tamanho da origem e espaço livre no destino medidos."}
	switch p.Estrategia {
	case "physical":
		if len(p.Bloqueios) > 1 {
			return p, nil
		}
		img, e := d.imagemRetida(ctx)
		if e != nil {
			return vazio, e
		}
		e = isolarImagem(ctx, b.Bytes, func(tmp ambiente) error { return atualizarFisico(ctx, o, tmp, f, b, true, avisar) }, img, d.serie)
		if e != nil {
			p.Bloqueios[0] = "Verificação física bloqueada: " + e.Error()
		} else {
			p.Bloqueios = []string{}
			p.Simulacao = append(p.Simulacao, "pg_upgrade --check aprovado em cópias descartáveis. Repetir antes da escrita.")
		}

	case "plain":
		p.Simulacao = append(p.Simulacao, "Triagem estrutural do script. psql não possui simulação integral segura. Sintaxe e efeitos no destino não testados.")
	case "archive":
		avisar("Testando leitura com pg_restore em cópia descartável")
		err := d.temporario(ctx, b.Bytes, func(a ambiente) error {
			soma, erro := a.enviar(ctx, f, avisar)
			if erro != nil || soma != b.SHA256 {
				return errors.New("falha ao verificar a cópia temporária")
			}
			for _, flag := range []string{"--list", "--file=/dev/null"} {
				if _, erro = a.executar(ctx, "pg_restore", flag, a.pasta()+"/backup"); erro != nil {
					return errors.New("pg_restore do destino não conseguiu ler o arquivo")
				}
			}
			return nil
		})
		if err != nil {
			return vazio, err
		}
		p.Simulacao = append(p.Simulacao, "Catálogo e conteúdo lidos pelo pg_restore do destino, sem conexão a um banco.")
	case "preparar-oids":
		if len(p.Bloqueios) > 0 {
			return p, nil
		}
		if anterior != nil && anterior.ID != "" && anterior.Estrategia == p.Estrategia && anterior.SHA256 == p.SHA256 && len(anterior.Bloqueios) == 0 && len(anterior.Simulacao) == len(p.Simulacao)+2 {
			p.Simulacao = append(p.Simulacao, anterior.Simulacao[len(p.Simulacao):]...)
			return p, ctx.Err()
		}
		e = d.temporario(ctx, tamanho, func(tmp ambiente) error {
			avisar("Inicializando destino descartável para o ensaio")
			if err := tmp.inicializar(ctx); err != nil {
				return err
			}
			if err := prepararSemOids(ctx, o, tmp, f, p, avisar, &p); err != nil {
				return err
			}
			if err := restaurarArquivo(ctx, tmp, "analise", tmp.pasta()+"/backup", avisar); err != nil {
				return err
			}
			estado, err := tmp.consultarPerfil(ctx, "analise", par.VersaoDestino, true)
			if err != nil || estado.Invalidos+estado.NaoValidadas != 0 {
				return errors.New("catálogo do ensaio inválido ou com restrições não validadas")
			}
			return nil
		})
		if e != nil {
			return vazio, e
		}
		p.Simulacao = append(p.Simulacao, "Ensaio concluído em cópias descartáveis. Remoção transacional, reexportação, restauração e catálogo conferidos. Valide os dados após a execução.")
	case "redump":
		avisar("Verificando exportação do schema sem gravar arquivo")
		if _, e = o.executar(ctx, "pg_dump", "-h", "/tmp", "--schema-only", "--lock-wait-timeout=10s", "--file=/dev/null", banco); e != nil {
			return vazio, errors.New("pg_dump não conseguiu exportar a estrutura da origem")
		}
		p.Simulacao = append(p.Simulacao, "Estrutura exportada para descarte com pg_dump --schema-only. Dados e restauração não testados.")
	}
	return p, ctx.Err()
}
