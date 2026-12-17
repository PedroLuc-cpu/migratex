package api

import (
	"context"
	"errors"
	"fmt"
	"github.com/pedroluc-cpu/migratex/internal/config"
	"github.com/pedroluc-cpu/migratex/internal/database/postgres"
	"github.com/pedroluc-cpu/migratex/internal/migration"

	"time"
)

func (s *Servidor) configuracao(id string) (config.Configuracao, error) {
	cfg, erro := config.CarregarLocal(s.arquivo(config.NomeArquivo))
	if erro != nil {
		return cfg, errors.New("configure migratex.yaml no servidor")
	}
	c, senha, erro := s.buscar(id)
	if erro != nil {
		return cfg, erro
	}
	cfg.BancoDeDados.StringConexao = c.url(senha) + "&search_path=" + c.Esquema
	return cfg, nil
}
func (s *Servidor) CriarMigracao(pedido NovaMigracao) Resposta {
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	defer s.liberar()
	cfg, erro := config.CarregarLocal(s.arquivo(config.NomeArquivo))
	if erro != nil {
		return recusar(400, "Configure migratex.yaml")
	}
	m, erro := migration.Criar(cfg.Migracoes.Diretorio, pedido.Nome, time.Now())
	if erro != nil {
		return recusar(400, "Nome inválido ou versão existente")
	}
	s.db.Exec("INSERT INTO auditoria(acao,alvo) VALUES('Criar migration',?)", m.Versao)
	return sucesso(m)
}
func (s *Servidor) Migracoes(contexto context.Context, codigo string, mostrar bool) Resposta {
	cfg, erro := s.configuracao(codigo)
	if erro != nil {
		return recusar(400, erro.Error())
	}
	ctx, fim := context.WithTimeout(contexto, 15*time.Second)
	defer fim()
	var historico []migration.Registro
	erro = postgres.ComLeitura(ctx, cfg, func(sessao *postgres.Sessao) error { var e error; historico, e = sessao.Historico(ctx, 0); return e })
	aviso := ""
	if erro != nil {
		aviso = erro.Error()
	}
	resumo := migration.Validar(ctx, cfg.Migracoes.Diretorio, historico, false)
	if erro = resumo.Erro(); erro != nil {
		aviso = erro.Error()
	}
	lista := []map[string]any{}
	for _, e := range resumo.Plano {
		estado := "pending"
		if aviso != "" {
			estado = "não confirmado"
		}
		if e.Registro != nil {
			estado = e.Registro.Estado
			if e.Registro.Checksum != e.Checksum || e.Registro.ChecksumDown != "" && e.Registro.ChecksumDown != e.ChecksumDown {
				estado = "checksum divergente"
			}
		}
		item := map[string]any{"Versao": e.Versao, "Nome": e.Nome, "Estado": estado, "Checksum": e.Checksum, "ChecksumDown": e.ChecksumDown, "Registro": e.Registro}
		if mostrar {
			item["Up"] = string(e.SQLUp)
			item["Down"] = string(e.SQLDown)
		}
		lista = append(lista, item)
	}
	return sucesso(map[string]any{"Itens": lista, "Historico": historico, "Aviso": aviso})
}
func (s *Servidor) executarMigracao(ctx context.Context, p Pedido, op *Operacao, avisar func(string)) error {
	cfg, erro := s.configuracao(p.Origem)
	if erro != nil {
		return erro
	}
	abrir := postgres.ComSessao
	if p.Tipo == "validar" {
		abrir = postgres.ComLeitura
	}
	return abrir(ctx, cfg, func(sessao *postgres.Sessao) error {
		motor := migration.Motor{Sessao: sessao, Diretorio: cfg.Migracoes.Diretorio, TempoLimite: cfg.Execucao.TempoLimite, Seguranca: migration.Politica{ConfirmarSempre: true, Bloquear: cfg.Seguranca.BloquearDestrutivas, Avisar: avisar}}
		switch p.Tipo {
		case "validar":
			resumo, erro := motor.Validar(ctx, true)
			op.Resultado = map[string]int{"Aplicadas": resumo.Aplicadas, "Pendentes": resumo.Pendentes, "Incompletas": resumo.Incompletas, "Divergentes": resumo.Divergentes}
			return erro
		case "up", "down":
			total, erro := motor.Executar(ctx, migration.Operacao{Reverter: p.Tipo == "down", Limite: 1, Revisar: func(fila []migration.Etapa) error {
				if len(fila) != 1 {
					return errors.New("não há migration disponível para esta ação")
				}
				hash := fila[0].Checksum
				if p.Tipo == "down" {
					hash = fila[0].ChecksumDown
				}
				if p.Versao != fila[0].Versao || p.Plano != hash {
					return errors.New("a fila ou o arquivo mudou. Recarregue e confirme novamente")
				}
				return nil
			}, Confirmar: func(context.Context, int) error { return nil }, Progresso: func(e migration.Etapa, i, n int, d time.Duration) {
				avisar(fmt.Sprintf("%d/%d · %s %s · %d ms", i, n, e.Versao, e.Nome, d.Milliseconds()))
			}})
			op.Resultado = total
			return erro
		default:
			if p.Versao == "" {
				return errors.New("informe a versão")
			}
			destino := ""
			if p.Tipo == "repair-applied" {
				destino = migration.Aplicada
			} else if p.Tipo == "repair-pending" {
				destino = migration.Pendente
			}
			total, erro := motor.Ajustar(ctx, migration.Pedido{Versao: p.Versao, Baseline: p.Tipo == "baseline", Destino: destino, Confirmar: func(_ context.Context, m string) error { avisar(m); return nil }})
			op.Resultado = total
			return erro
		}
	})
}
