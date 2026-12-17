package upgrade

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Execucao struct {
	Operacao Operacao
	Pasta    string
	servico  Servico
	avisar   func(string)
	impacto  bool
}

func (e *Execucao) persistir() error {
	return e.servico.salvar(e.Operacao.ID, e.Operacao)
}

func (e *Execucao) mudar(estado Estado) error {
	op := &e.Operacao
	op.Estado = estado
	op.Estados = append(op.Estados, estado)
	return e.persistir()
}

func (e *Execucao) Etapa(ctx context.Context, nome string, impacto bool, acao func() error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	op := &e.Operacao
	op.Atual = nome
	evento := Evento{Etapa: nome, Inicio: time.Now().UTC(), Resultado: "Running"}
	op.Eventos = append(op.Eventos, evento)
	if erro := e.persistir(); erro != nil {
		return erro
	}
	if e.avisar != nil {
		e.avisar(nome)
	}
	e.impacto = e.impacto || impacto
	erro := acao()
	evento.DuracaoMS = time.Since(evento.Inicio).Milliseconds()
	evento.Resultado = "OK"
	if erro != nil {
		evento.Resultado = "Failed"
	}
	op.Eventos[len(op.Eventos)-1] = evento
	return errors.Join(erro, e.persistir())
}

type Confirmacao struct {
	Plano, Parada     string
	EscritasSuspensas bool
}

func (s Servico) Executar(ctx context.Context, id string, aceite Confirmacao, avisar func(string)) (Operacao, error) {
	plano, erro := s.Plano(id)
	if erro != nil {
		return Operacao{}, erro
	}
	if plano.Bloqueado() || aceite.Plano != id || !aceite.EscritasSuspensas || plano.Estrategia == "physical" && aceite.Parada != id {
		return Operacao{}, fmt.Errorf("plano bloqueado ou confirmação insuficiente")
	}
	e := &Execucao{servico: s, avisar: avisar, Operacao: Operacao{ID: identificador("OP"), Plano: plano, Inicio: time.Now().UTC()}}
	op := &e.Operacao
	if erro := s.reservar(id+".usado", op.ID); erro != nil {
		return Operacao{}, erro
	}
	if erro := e.mudar(Pendente); erro != nil {
		return *op, erro
	}
	if avisar != nil {
		avisar(op.ID)
	}
	ctx, cancelar := context.WithTimeout(ctx, s.TempoLimite)
	defer cancelar()
	go s.observarCancelamento(ctx, op.ID, cancelar)
	erro = e.rodar(ctx)
	if erro == nil && ctx.Err() != nil {
		erro = ctx.Err()
	}
	final := Concluida
	if erro != nil {
		op.Erro = erro.Error()
		final = Falhou
		if ctx.Err() != nil {
			erro = errors.Join(erro, e.mudar(Cancelando))
			final = Cancelada
		}
		if e.impacto {
			final = Recuperacao
		}
	} else {
		for _, conjunto := range [][]Verificacao{plano.Verificacoes, op.Validacao} {
			for _, v := range conjunto {
				if v.Resultado != Compativel {
					final = ComAvisos
				}
			}
		}
	}
	for _, etapa := range plano.Etapas[min(len(op.Eventos), len(plano.Etapas)):] {
		op.Eventos = append(op.Eventos, Evento{Etapa: etapa, Resultado: "Skipped"})
	}
	op.Fim = time.Now().UTC()
	op.DuracaoMS = op.Fim.Sub(op.Inicio).Milliseconds()
	erro = errors.Join(erro, e.mudar(final))
	return *op, erro
}

func (e *Execucao) rodar(ctx context.Context) (resultado error) {
	s := e.servico
	op := &e.Operacao
	p := op.Plano
	if erro := e.mudar(Preparando); erro != nil {
		return erro
	}
	for _, cluster := range []string{p.Origem.Cluster, p.Destino.Cluster} {
		nome := fmt.Sprintf("cluster-%x.lock", []byte(cluster))
		if erro := s.reservar(nome, op.ID); erro != nil {
			return erro
		}
		defer func() {
			if erro := os.Remove(filepath.Join(s.Pasta, nome)); erro != nil {
				resultado = errors.Join(resultado, erro)
			}
		}()
	}
	e.Pasta = filepath.Join(s.Pasta, op.ID)
	if erro := os.Mkdir(e.Pasta, 0700); erro != nil {
		return erro
	}
	if erro := e.Etapa(ctx, "Revalidar plano", false, func() error { _, erro := s.Conferir(ctx, p.ID); return erro }); erro != nil {
		return erro
	}
	estrategia, erro := s.Banco.Estrategia(p.Estrategia)
	if erro != nil {
		return erro
	}
	if erro := e.mudar(Executando); erro != nil {
		return erro
	}
	if erro := estrategia.Executar(ctx, e); erro != nil {
		return erro
	}
	if !op.Backup.Verificado {
		return fmt.Errorf("backup não verificado")
	}
	if erro := e.mudar(Validando); erro != nil {
		return erro
	}
	return e.Etapa(ctx, "Validar destino", true, func() error {
		verificacoes, erro := s.Banco.Validar(ctx, p)
		op.Validacao = verificacoes
		return resultadoValidacao(verificacoes, erro)
	})
}

func resultadoValidacao(lista []Verificacao, erro error) error {
	if erro != nil {
		return erro
	}
	if len(lista) == 0 {
		return fmt.Errorf("validação ausente")
	}
	for _, v := range lista {
		if v.Resultado != Compativel && v.Resultado != Aviso {
			return fmt.Errorf("validação falhou: %s", v.Item)
		}
	}
	return nil
}

func (s Servico) Revalidar(ctx context.Context, id string) ([]Verificacao, error) {
	op, erro := s.Status(id)
	if erro != nil {
		return nil, erro
	}
	if op.Fim.IsZero() {
		return nil, fmt.Errorf("operação ainda não finalizada")
	}
	lista, erro := s.Banco.Validar(ctx, op.Plano)
	return lista, resultadoValidacao(lista, erro)
}

func (s Servico) Cancelar(id string) error {
	op, erro := s.Status(id)
	if erro != nil {
		return erro
	}
	if !op.Fim.IsZero() {
		return errors.New("operação já finalizada")
	}
	return s.reservar(id+".cancelar", id)
}

func (s Servico) observarCancelamento(ctx context.Context, id string, cancelar context.CancelFunc) {
	relogio := time.NewTicker(250 * time.Millisecond)
	defer relogio.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-relogio.C:
			if _, erro := os.Stat(filepath.Join(s.Pasta, id+".cancelar")); erro == nil {
				cancelar()
				return
			}
		}
	}
}

func (s Servico) VerificarBackup(ctx context.Context, id string) (Backup, error) {
	op, erro := s.Status(id)
	if erro != nil {
		return Backup{}, erro
	}
	if op.Fim.IsZero() || !op.Backup.Verificado || op.Backup.SHA256 == "" {
		return Backup{}, errors.New("backup sem verificação inicial ou operação em andamento")
	}
	if erro = s.Banco.VerificarBackup(ctx, filepath.Join(s.Pasta, id), op); erro != nil {
		return Backup{}, erro
	}
	return op.Backup, nil
}
