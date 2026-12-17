package api

// O resumo usa somente operações persistidas, sem consultar os servidores externos.
type Resumo struct {
	Bancos, Atualizacoes, Intervencoes, FalhasValidacao int
	Validacoes                                          []Validacao
}
type Validacao struct {
	Nome, Data                                     string
	Aplicadas, Pendentes, Incompletas, Divergentes int
}

func (s *Servidor) Resumo() Resposta {
	var resultado Resumo
	if s.db.QueryRow(`SELECT count(distinct json_array(json_extract(ficha,'$.Host'),json_extract(ficha,'$.Porta'),json_extract(ficha,'$.Banco'))) FROM conexoes WHERE json_extract(ficha,'$.Estado')='Disponível'`).Scan(&resultado.Bancos) != nil {
		return recusar(500, "Resumo de bancos indisponível")
	}
	if s.db.QueryRow(`WITH lista AS (select json_extract(registro,'$.Tipo') tipo,json_extract(registro,'$.Estado') estado from operacoes)
select count(*) filter(where tipo='upgrade' and estado in ('Completed','CompletedWithWarnings')),count(*) filter(where tipo='upgrade' and estado='RecoveryRequired'),count(*) filter(where tipo in ('validar','revalidar') and estado='Failed') from lista`).Scan(&resultado.Atualizacoes, &resultado.Intervencoes, &resultado.FalhasValidacao) != nil {
		return recusar(500, "Resumo de operações indisponível")
	}
	linhas, erro := s.db.Query(`WITH verificacoes AS (SELECT registro,row_number() OVER (PARTITION BY json_extract(registro,'$.Origem') ORDER BY rowid DESC) pos FROM operacoes WHERE json_extract(registro,'$.Tipo')='validar' AND json_extract(registro,'$.Fim') IS NOT NULL)
SELECT json_extract(registro,'$.Origem'),json_extract(registro,'$.Fim'),json_extract(registro,'$.Resultado.Aplicadas'),json_extract(registro,'$.Resultado.Pendentes'),json_extract(registro,'$.Resultado.Incompletas'),json_extract(registro,'$.Resultado.Divergentes') from verificacoes where pos=1 AND json_extract(registro,'$.Resultado.Aplicadas') IS NOT NULL`)
	if erro != nil {
		return recusar(500, "Validações indisponíveis")
	}
	defer linhas.Close()
	for linhas.Next() {
		var v Validacao
		if linhas.Scan(&v.Nome, &v.Data, &v.Aplicadas, &v.Pendentes, &v.Incompletas, &v.Divergentes) != nil {
			return recusar(500, "Validação ilegível")
		}
		resultado.Validacoes = append(resultado.Validacoes, v)
	}
	return sucesso(resultado)
}
