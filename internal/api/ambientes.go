package api

import (
	"context"
	"crypto/rand"
	"errors"
	"github.com/pedroluc-cpu/migratex/internal/studio"
	"time"
)

func (s *Servidor) PrepararAmbiente(id, papel, serie, confirmacao string) Resposta {
	if s.PastaDesktop == "" || id == "" || confirmacao != papel+" "+serie+" "+id || len(serie) > 4 {
		return recusar(400, "Confirme a ação, série e workspace")
	}
	if !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	caminho, b, e := s.fonteStudio(id)
	var analisado int
	if e != nil || s.db.QueryRow("SELECT 1 FROM analises_studio a JOIN operacoes o ON o.id=a.id WHERE a.workspace=? AND json_extract(o.registro,'$.Estado')='Completed' LIMIT 1", id).Scan(&analisado) != nil {
		s.liberar()
		return recusar(400, "Conclua uma análise do backup primeiro")
	}
	if papel == "baixar" {
		if !studio.SerieDisponivel(serie) {
			s.liberar()
			return recusar(400, "Série inválida")
		}
	} else if e = studio.ValidarPapel(papel, serie, b); e != nil {
		s.liberar()
		return recusar(400, e.Error())
	}
	op := Operacao{ID: rand.Text(), Tipo: "ambiente-" + papel, Origem: id, Destino: serie, Estado: "Pending", Inicio: time.Now().UTC(), Responsavel: "Administrador local", Eventos: []string{"Confirmação: " + confirmacao}}
	if papel != "baixar" {
		var ativo bool
		if !s.prepararAmbientes() || s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM ambientes_studio a JOIN operacoes o ON o.id=a.id WHERE a.workspace=? AND a.estado NOT IN ('Removed','Failed') AND a.container<>'' AND json_extract(o.registro,'$.Tipo')=?)", id, op.Tipo).Scan(&ativo) != nil || ativo {
			s.liberar()
			return recusar(409, "Verifique e remova o ambiente anterior desse papel antes de criar outro")
		}
	}
	return s.agendar(op, false, true, func(ctx context.Context, op *Operacao, avisar func(string)) error {
		if papel == "baixar" {
			if studio.Nativo(ctx) {
				return studio.InstalarRuntime(ctx, serie, "", avisar)
			}
			avisar("Baixando docker.io/library/postgres:" + serie)
			return studio.Baixar(ctx, serie)
		}
		if !s.alterar("Criar "+papel, op.ID, "INSERT INTO ambientes_studio(id,workspace,estado,versao) VALUES(?,?,'Creating',?)", op.ID, id, serie) {
			return errors.New("falha ao registrar ambiente")
		}
		versao, erro := studio.Preparar(ctx, papel, serie, caminho, b, avisar, studio.Retencao{ID: op.ID, Registrar: func(container string) error {
			estado := "Creating"
			if papel == "origem" {
				estado = "Restoring"
			}
			if !s.alterar("Reter "+papel, op.ID, "UPDATE ambientes_studio SET container=?,estado=? WHERE id=?", container, estado, op.ID) {
				return errors.New("falha ao registrar contêiner")
			}
			return nil
		}})
		estado := "Available"
		if erro != nil {
			estado = "Failed"
		}
		if !s.alterar(papel+": "+estado, op.ID, "UPDATE ambientes_studio SET estado=?,versao=?,verificado=CURRENT_TIMESTAMP WHERE id=?", estado, versao, op.ID) {
			return errors.New("confira o ambiente local. Falha ao salvar estado")
		}
		return erro
	})
}

func (s *Servidor) InstalarPostgres(serie, arquivo string) Resposta {
	if s.PastaDesktop == "" || !studio.Nativo(s.ctx) || !studio.SerieDisponivel(serie) {
		return recusar(400, "Escolha uma versão nativa")
	}
	if !s.reservar() {
		return recusar(409, "Outra operação em andamento")
	}
	op := Operacao{ID: rand.Text(), Tipo: "ambiente-baixar", Destino: serie, Estado: "Pending", Inicio: time.Now().UTC(), Responsavel: "Administrador local"}
	return s.agendar(op, false, true, func(ctx context.Context, op *Operacao, avisar func(string)) error {
		return studio.InstalarRuntime(ctx, serie, arquivo, avisar)
	})
}
func (s *Servidor) ModoPostgres(docker bool) Resposta {
	if s.PastaDesktop == "" || !s.reservar() {
		return recusar(409, "Aguarde a operação atual")
	}
	defer s.liberar()
	if e := studio.SelecionarRuntime(s.ctx, docker); e != nil {
		return recusar(400, e.Error())
	}
	return sucesso(true)
}
