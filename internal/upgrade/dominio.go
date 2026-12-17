// Package upgrade coordena operações sem conhecer ferramentas ou drivers específicos.
package upgrade

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type Resultado string

const (
	Compativel    Resultado = "Compatible"
	Aviso         Resultado = "Warning"
	Incompativel  Resultado = "Incompatible"
	Manual        Resultado = "ManualInterventionRequired"
	NaoVerificado Resultado = "NotChecked"
)

type Verificacao struct {
	Item      string
	Resultado Resultado
	Detalhe   string
}

type Banco struct {
	Alias, Versao, Cluster, Identidade, Codificacao, Locale, Plataforma string
	Numero                                                              int
	Bytes                                                               int64
	Bancos, Esquemas, Papeis, Espacos, Bibliotecas                      []string
	Extensoes, Disponiveis, Objetos, Dados, Permissoes, Parametros      map[string]string
	Vazio, Primario, Administrador                                      bool
}

type Plano struct {
	ID, Assinatura, Estrategia             string
	Origem, Destino                        Banco
	Ferramentas                            map[string]string
	Verificacoes                           []Verificacao
	Etapas, Riscos, Criterios              []string
	Backup, Indisponibilidade, Recuperacao string
	EspacoEstimado                         int64
}

func (p Plano) Bloqueado() bool {
	for _, v := range p.Verificacoes {
		switch v.Resultado {
		case Compativel, Aviso:
		default:
			return true
		}
	}
	return len(p.Verificacoes) == 0
}

func (p Plano) assinatura() string {
	p.ID = ""
	p.Assinatura = ""
	// Tamanhos físicos oscilam por manutenção. Os limites de espaço são reavaliados.
	p.Origem.Bytes = 0
	p.Destino.Bytes = 0
	p.EspacoEstimado = 0
	dados, _ := json.Marshal(p)
	return fmt.Sprintf("%x", sha256.Sum256(dados))
}

func identificador(prefixo string) string {
	var bytes [16]byte
	rand.Read(bytes[:])
	return prefixo + "-" + hex.EncodeToString(bytes[:])
}

type Estado string

const (
	Pendente    Estado = "Pending"
	Preparando  Estado = "Preparing"
	Validando   Estado = "Validating"
	Executando  Estado = "Running"
	Cancelando  Estado = "CancelRequested"
	Cancelada   Estado = "Cancelled"
	Concluida   Estado = "Completed"
	ComAvisos   Estado = "CompletedWithWarnings"
	Falhou      Estado = "Failed"
	Recuperacao Estado = "RecoveryRequired"
)

type Backup struct {
	Arquivo, Formato, SHA256 string
	Bytes                    int64
	Criado                   time.Time
	Verificado               bool
}
type Evento struct {
	Etapa, Resultado string
	Inicio           time.Time
	DuracaoMS        int64
}
type Processo struct {
	Ferramenta                       string
	Argumentos                       []string
	Codigo                           int
	DuracaoMS, BytesSaida, BytesErro int64
}
type Operacao struct {
	ID          string
	Plano       Plano
	Estado      Estado
	Estados     []Estado
	Inicio, Fim time.Time
	DuracaoMS   int64
	Atual, Erro string
	Eventos     []Evento
	Processos   []Processo
	Backup      Backup
	Validacao   []Verificacao
}

type Estrategia interface {
	Executar(context.Context, *Execucao) error
}
type Analisador interface {
	Inspecionar(context.Context, string) (Banco, error)
	Analisar(context.Context, string, string, string, string) (Plano, error)
}
type Validador interface {
	Validar(context.Context, Plano) ([]Verificacao, error)
}
type VerificadorBackup interface {
	VerificarBackup(context.Context, string, Operacao) error
}
type Adaptador interface {
	VerificadorBackup
	Analisador
	Validador
	Estrategia(string) (Estrategia, error)
}

type Servico struct {
	Banco       Adaptador
	Pasta       string
	TempoLimite time.Duration
}

func (s Servico) Analisar(ctx context.Context, origem, destino, estrategia string) (Plano, error) {
	if origem == "" || destino == "" || origem == destino {
		return Plano{}, errors.New("informe aliases diferentes para origem e destino")
	}
	if _, erro := s.Banco.Estrategia(estrategia); erro != nil {
		return Plano{}, erro
	}
	plano, erro := s.Banco.Analisar(ctx, origem, destino, estrategia, s.Pasta)
	if erro != nil {
		return Plano{}, erro
	}
	plano.Assinatura = plano.assinatura()
	return plano, nil
}

func (s Servico) Planejar(ctx context.Context, origem, destino, estrategia string) (Plano, error) {
	plano, erro := s.Analisar(ctx, origem, destino, estrategia)
	if erro != nil {
		return Plano{}, erro
	}
	plano.ID = identificador("UP")
	return plano, s.salvar(plano.ID, plano)
}

func (s Servico) Conferir(ctx context.Context, id string) (Plano, error) {
	plano, erro := s.Plano(id)
	if erro != nil {
		return Plano{}, erro
	}
	if plano.Bloqueado() {
		return plano, errors.New("plano bloqueado; resolva as verificações e gere outro plano")
	}
	atual, erro := s.Analisar(ctx, plano.Origem.Alias, plano.Destino.Alias, plano.Estrategia)
	if erro != nil {
		return plano, erro
	}
	if atual.Bloqueado() || atual.Assinatura != plano.Assinatura {
		return plano, errors.New("ambiente alterado; gere um novo plano")
	}
	return plano, nil
}
