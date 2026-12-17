package postgres

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	u "github.com/pedroluc-cpu/migratex/internal/upgrade"
)

type logica struct{ Adaptador }
type fisica struct{ Adaptador }

func (a Adaptador) Estrategia(nome string) (u.Estrategia, error) {
	switch nome {
	case "logical":
		return logica{a}, nil
	case "physical":
		return fisica{a}, nil
	default:
		return nil, fmt.Errorf("estratégia inválida; use logical ou physical")
	}
}

func avaliar(item string, ok bool, negativo u.Resultado, detalhe string) u.Verificacao {
	if ok {
		return u.Verificacao{Item: item, Resultado: u.Compativel, Detalhe: "verificado"}
	}
	return u.Verificacao{Item: item, Resultado: negativo, Detalhe: detalhe}
}

func compatibilidade(o, d u.Banco, estrategia string) []u.Verificacao {
	alvo := principal(d.Numero)
	lista := []u.Verificacao{
		avaliar("Versões", o.Numero >= 90200 && principal(o.Numero) != alvo && o.Numero < d.Numero && (alvo == 17 || alvo == 18), u.Incompativel, "exige PostgreSQL 9.2 ou posterior e destino 17 ou 18 de versão principal superior"),
		avaliar("Clusters", o.Cluster != "" && d.Cluster != "" && o.Cluster != d.Cluster, u.Incompativel, "clusters iguais ou sem identidade verificável"),
		avaliar("Destino vazio", d.Vazio, u.Incompativel, "provisione um banco novo, sem objetos de aplicação"),
		avaliar("Conexões primárias", o.Primario && d.Primario, u.Incompativel, "não use réplicas"),
		avaliar("Privilégios", o.Administrador && d.Administrador, u.Manual, "esta versão exige operadores PostgreSQL administrativos para inspeção completa"),
		avaliar("Encoding e locale", o.Codificacao == d.Codificacao && o.Locale == d.Locale, u.Manual, "inicialize o destino com o mesmo encoding, LC_COLLATE e LC_CTYPE"),
		avaliar("Tablespaces", len(o.Espacos) == 0 && len(d.Espacos) == 0, u.Manual, "tablespaces personalizados exigem mapeamento e backup externo"),
		avaliar("Índices e restrições", strings.HasPrefix(o.Objetos["inválidos"], "0:"), u.Manual, "valide as restrições e reconstrua índices inválidos na origem"),
		avaliar("Bibliotecas", len(o.Bibliotecas) == 0 && o.Parametros["shared_preload_libraries"] == "", u.Manual, "revise bibliotecas nativas e shared_preload_libraries antes de migrar"),
		{Item: "Aplicação e collations", Resultado: u.Aviso, Detalhe: "teste aplicação, ordenação, tipos e mudanças das notas de cada versão; locale igual não comprova equivalência"},
		{Item: "Backup", Resultado: u.Aviso, Detalhe: "será criado e verificado antes de modificar o destino; mantenha uma cópia independente"},
	}
	if o.Numero < 100000 {
		lista = append(lista, u.Verificacao{Item: "Identidade legada", Resultado: u.Aviso, Detalhe: "Antes do PostgreSQL 10 a identificação usa host e porta. Confirme o cluster e evite aliases alternativos."})
	}
	if estrategia == "logical" {
		for _, papel := range o.Papeis {
			if !slices.Contains(d.Papeis, papel) {
				lista = append(lista, u.Verificacao{Item: "Roles", Resultado: u.Manual, Detalhe: "provisione as roles da origem antes do restore"})
				break
			}
		}
	} else {
		lista = append(lista, avaliar("Escopo físico", o.Numero >= 140000 && len(o.Bancos) == 1 && len(d.Bancos) == 1 && o.Bancos[0] == "postgres" && d.Bancos[0] == "postgres", u.Incompativel, "suporte físico restrito a clusters locais 14+ com apenas o banco postgres"),
			avaliar("Checksums e blocos", o.Parametros["data_checksums"] == d.Parametros["data_checksums"] && o.Parametros["block_size"] == d.Parametros["block_size"], u.Incompativel, "alinhe checksums e tamanho de bloco na inicialização do destino"))
	}
	for _, nome := range slices.Sorted(maps.Keys(o.Extensoes)) {
		versao := o.Extensoes[nome]
		disponivel := slices.Contains(strings.Split(d.Disponiveis[nome], ","), versao)
		lista = append(lista, avaliar("Extensão "+nome, disponivel, u.Incompativel, "instale a versão "+versao+" no destino e confirme compatibilidade do fornecedor"))
	}
	return lista
}

func (a Adaptador) Analisar(ctx context.Context, origem, destino, estrategia, pasta string) (u.Plano, error) {
	o, erro := a.Inspecionar(ctx, origem)
	if erro != nil {
		return u.Plano{}, erro
	}
	d, erro := a.semConsultas().Inspecionar(ctx, destino)
	if erro != nil {
		return u.Plano{}, erro
	}
	p := u.Plano{Origem: o, Destino: d, Estrategia: estrategia, Ferramentas: map[string]string{}, Verificacoes: compatibilidade(o, d, estrategia), EspacoEstimado: 2*o.Bytes + 64<<20,
		Riscos:            []string{"Scripts restaurados executam código da origem. Use somente fontes confiáveis.", "Mantenha backup externo e teste a aplicação antes do cutover.", "Revise notas de versão, roles, configurações e collations."},
		Indisponibilidade: "Suspender escritas antes da confirmação até a validação e troca manual.",
		Criterios:         []string{"versão e identidade do destino", "objetos e extensões", "dados e sequências", "permissões", "consultas configuradas"},
		Etapas:            []string{"Revalidar plano", "Criar backup", "Verificar backup"}}
	antigo, erro := a.acesso(origem)
	if erro != nil {
		return p, erro
	}
	novo, erro := a.acesso(destino)
	if erro != nil {
		return p, erro
	}
	ferramentas := func(b acesso, versao int, prefixo string, nomes ...string) {
		for _, nome := range nomes {
			assinatura, erro := identificar(ctx, pasta, b.Binarios, nome, principal(versao))
			if erro != nil {
				p.Verificacoes = append(p.Verificacoes, u.Verificacao{Item: prefixo + nome, Resultado: u.Incompativel, Detalhe: "confira bin_dir, versão e permissões"})
				continue
			}
			p.Ferramentas[prefixo+nome] = assinatura
			p.Verificacoes = append(p.Verificacoes, avaliar(prefixo+nome, true, u.Incompativel, ""))
		}
	}
	if estrategia == "logical" {
		p.Backup = "banco.dump (pg_dump custom, SHA-256, catálogo e leitura integral)"
		p.Recuperacao = "Preserve a origem congelada. Isole o destino parcial e provisione outro banco vazio antes de repetir."
		p.Etapas = append(p.Etapas, "Restaurar banco")
		ferramentas(novo, d.Numero, "", "pg_dump", "pg_restore")
		p.Verificacoes = append(p.Verificacoes, u.Verificacao{Item: "Espaço remoto", Resultado: u.Aviso, Detalhe: "confirme manualmente espaço para dados, índices, WAL e temporários no servidor de destino"})
	} else {
		p.Backup = "base (pg_basebackup plain e pg_verifybackup)"
		p.Recuperacao = "Mantenha clusters parados se houver falha. Confira diretórios, WAL e logs antes de reativar a origem preservada. Não execute delete_old_cluster."
		p.Indisponibilidade = "Parada dos dois clusters locais. Garanta acesso exclusivo e suspenda serviços de reinício automático."
		p.Etapas = append(p.Etapas, "Parar destino", "Parar origem", "Verificar clusters", "Atualizar cluster", "Iniciar destino", "Atualizar estatísticas")
		ferramentas(antigo, o.Numero, "origem/", "postgres", "pg_ctl", "pg_controldata", "pg_basebackup", "pg_verifybackup")
		ferramentas(novo, d.Numero, "destino/", "postgres", "pg_ctl", "pg_controldata", "pg_upgrade", "vacuumdb")
		p.Verificacoes = append(p.Verificacoes, ambienteFisico(ctx, pasta, antigo, novo, p)...)
	}
	p.Etapas = append(p.Etapas, "Validar destino")
	espaco, erro := livre(pasta)
	p.Verificacoes = append(p.Verificacoes, avaliar("Espaço para backup", erro == nil && espaco >= p.EspacoEstimado, u.NaoVerificado, "libere espaço no volume de estado ou verifique permissões"))
	if antigo.Local || novo.Local {
		p.Verificacoes = append(p.Verificacoes, u.Verificacao{Item: "TLS", Resultado: u.Aviso, Detalhe: "perfil sem TLS: use somente rede isolada"})
	}
	return p, ctx.Err()
}

func (a Adaptador) Validar(ctx context.Context, p u.Plano) ([]u.Verificacao, error) {
	d, erro := a.Inspecionar(ctx, p.Destino.Alias)
	if erro != nil {
		return nil, erro
	}
	o := p.Origem
	lista := []u.Verificacao{
		avaliar("Operacional", d.Primario && d.Numero == p.Destino.Numero && d.Cluster == p.Destino.Cluster && d.Identidade == p.Destino.Identidade, u.Incompativel, "versão ou identidade diferente do destino planejado"),
		avaliar("Estrutura", maps.Equal(o.Objetos, d.Objetos) && slices.Equal(o.Esquemas, d.Esquemas), u.Incompativel, "inventários de objetos, índices ou restrições divergentes"),
		avaliar("Dados e sequências", maps.Equal(o.Dados, d.Dados), u.Incompativel, "contagem, conteúdo ou sequência divergente"),
		avaliar("Extensões", maps.Equal(o.Extensoes, d.Extensoes), u.Incompativel, "extensões ou versões divergentes"),
		avaliar("Permissões", maps.Equal(o.Permissoes, d.Permissoes), u.Incompativel, "ACL ou propriedade divergente"),
		{Item: "Revisão manual", Resultado: u.Aviso, Detalhe: "teste a aplicação e as permissões efetivas; definições completas e efeitos de funções não foram comprovados"},
	}
	for _, nome := range o.Papeis {
		if !slices.Contains(d.Papeis, nome) {
			lista = append(lista, avaliar("Roles", false, u.Incompativel, "role ausente"))
			break
		}
	}
	for chave, valor := range o.Parametros {
		if strings.HasPrefix(chave, "check:") {
			lista = append(lista, avaliar(chave, d.Parametros[chave] == valor, u.Incompativel, "consulta alterada"))
		}
	}
	sort.Slice(lista, func(i, j int) bool { return lista[i].Item < lista[j].Item })
	return lista, nil
}

// O destino vazio ainda não possui as tabelas da aplicação.
func (a Adaptador) semConsultas() Adaptador { a.Verificacoes = nil; return a }
