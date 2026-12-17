package api

import (
	"context"
	"errors"
	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
	pg "github.com/pedroluc-cpu/migratex/internal/upgrade/postgres"

	"os"
	"path/filepath"
	"strings"
	"time"
)

func (s *Servidor) Atualizacoes() Resposta {
	servico, erro := s.abrirUpgrade()
	if erro != nil {
		return recusar(400, "Configure upgrade.yaml com os aliases das conexões e diretórios confiáveis")
	}
	arquivos, erro := os.ReadDir(servico.Pasta)
	if erro != nil {
		return recusar(500, "Estado indisponível")
	}
	lista := []u.Operacao{}
	for _, arq := range arquivos {
		if strings.HasPrefix(arq.Name(), "OP-") && strings.HasSuffix(arq.Name(), ".json") {
			if op, erro := servico.Status(strings.TrimSuffix(arq.Name(), ".json")); erro == nil {
				lista = append(lista, op)
			}
		}
	}
	return sucesso(lista)
}
func (s *Servidor) upgrade(ctx context.Context, p Pedido, op *Operacao, avisar func(string)) error {
	servico, erro := s.abrirUpgrade()
	if erro != nil {
		return errors.New("configure upgrade.yaml")
	}
	ctx, fim := context.WithTimeout(ctx, servico.TempoLimite)
	defer fim()
	a := servico.Banco.(pg.Adaptador)
	automatico := a.Servidores == nil
	if automatico {
		a.Servidores = make(map[string]pg.Servidor)
	}
	for _, id := range []string{p.Origem, p.Destino} {
		if id == "" {
			continue
		}
		c, senha, erro := s.buscar(id)
		if erro != nil {
			return erro
		}
		perfil, ok := a.Servidores[c.Nome]
		if !ok && !automatico {
			return errors.New("configure o alias em upgrade.yaml")
		}
		if automatico {
			perfil.Local = c.SSL == "disable"
			perfil.Binarios = s.Ferramentas()
		}
		perfil.URL = c.url(senha)
		a.Servidores[c.Nome] = perfil
	}
	servico.Banco = a
	switch p.Tipo {
	case "inspecionar":
		op.Resultado, erro = a.Inspecionar(ctx, op.Origem)
	case "planejar":
		op.Resultado, erro = servico.Planejar(ctx, op.Origem, op.Destino, p.Estrategia)
	case "revalidar", "backup":
		anterior, e := servico.Status(p.Plano)
		if e != nil || anterior.Plano.Origem.Alias != op.Origem || anterior.Plano.Destino.Alias != op.Destino {
			return errors.New("operação incompatível")
		}
		if p.Tipo == "backup" {
			op.Resultado, erro = servico.VerificarBackup(ctx, p.Plano)
		} else {
			op.Resultado, erro = servico.Revalidar(ctx, p.Plano)
		}
	default:
		plano, e := servico.Plano(p.Plano)
		if e != nil || plano.Origem.Alias != op.Origem || plano.Destino.Alias != op.Destino {
			return errors.New("plano incompatível")
		}
		if p.Tipo == "conferir" {
			op.Resultado, erro = servico.Conferir(ctx, p.Plano)
		} else {
			resultado, e := servico.Executar(ctx, p.Plano, u.Confirmacao{Plano: p.Plano, Parada: p.Parada, EscritasSuspensas: p.Suspensas}, avisar)
			if resultado.ID != "" {
				op.Estado = string(resultado.Estado)
				op.Resultado = resultado
			}
			erro = e
		}
	}
	return erro
}

func (s *Servidor) Ferramentas() string {
	if s.PastaDesktop == "" {
		return ""
	}
	dados, erro := os.ReadFile(filepath.Join(s.PastaDesktop, "postgres-bin.txt"))
	if erro != nil {
		return ""
	}
	return string(dados)
}
func (s *Servidor) abrirUpgrade() (u.Servico, error) {
	arquivo := s.arquivo("upgrade.yaml")
	if _, erro := os.Stat(arquivo); s.PastaDesktop == "" || !os.IsNotExist(erro) {
		return pg.Abrir(arquivo)
	}
	pasta := filepath.Join(s.PastaDesktop, "Atualizacoes")
	if erro := os.MkdirAll(pasta, 0700); erro != nil {
		return u.Servico{}, erro
	}
	cfg := pg.Configuracao{Pasta: pasta, Timeout: time.Hour}
	return u.Servico{Banco: pg.Adaptador{Configuracao: cfg}, Pasta: pasta, TempoLimite: cfg.Timeout}, nil
}
