package upgrade

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"
)

func JSON(saida io.Writer, valor any) error {
	enc := json.NewEncoder(saida)
	enc.SetIndent("", "  ")
	return enc.Encode(valor)
}

func seguro(texto string) string {
	return strings.NewReplacer("\n", " ", "\r", " ", "<", "&lt;", ">", "&gt;", "[", "\\[", "`", "'").Replace(texto)
}

func Resumo(p Plano) string {
	var texto strings.Builder
	fmt.Fprintf(&texto, "# Plano %s\n\n%s (%s) → %s (%s) · %s\n\n", p.ID, p.Origem.Alias, seguro(p.Origem.Versao), p.Destino.Alias, seguro(p.Destino.Versao), p.Estrategia)
	fmt.Fprintf(&texto, "Backup previsto em %s\n\nEstimativa local de %d bytes. %s\n\n", p.Backup, p.EspacoEstimado, p.Indisponibilidade)
	for _, risco := range p.Riscos {
		fmt.Fprintf(&texto, "- %s\n", risco)
	}
	texto.WriteString("\n## Verificações\n\n")
	for _, v := range p.Verificacoes {
		fmt.Fprintf(&texto, "- %s · %s — %s\n", v.Resultado, seguro(v.Item), seguro(v.Detalhe))
	}
	texto.WriteString("\n## Ferramentas\n\n")
	for _, nome := range slices.Sorted(maps.Keys(p.Ferramentas)) {
		fmt.Fprintf(&texto, "- %s\n", seguro(p.Ferramentas[nome]))
	}
	texto.WriteString("\n## Etapas\n\n")
	for i, nome := range p.Etapas {
		fmt.Fprintf(&texto, "%d. %s\n", i+1, nome)
	}
	fmt.Fprintf(&texto, "\n## Critérios\n\n%s\n\n## Recuperação\n\n%s\n", strings.Join(p.Criterios, ", "), p.Recuperacao)
	if p.Bloqueado() {
		texto.WriteString("\n**Execução bloqueada.**\n")
	}
	return texto.String()
}

func Relatar(saida io.Writer, op Operacao, formato string) error {
	if formato == "json" {
		return JSON(saida, op)
	}
	if formato != "markdown" {
		return fmt.Errorf("use json ou markdown")
	}
	var texto strings.Builder
	fmt.Fprintf(&texto, "# Operação %s · %s\n\nInício %s · duração %d ms\n\n", op.ID, op.Estado, op.Inicio.Format(time.RFC3339), op.DuracaoMS)
	if !op.Fim.IsZero() {
		fmt.Fprintf(&texto, "Fim %s\n\n", op.Fim.Format(time.RFC3339))
	}
	texto.WriteString(Resumo(op.Plano))
	texto.WriteString("\n## Execução\n\n")
	for _, evento := range op.Eventos {
		fmt.Fprintf(&texto, "- %s · %s · %d ms\n", evento.Etapa, evento.Resultado, evento.DuracaoMS)
	}
	for _, etapa := range op.Plano.Etapas[min(len(op.Eventos), len(op.Plano.Etapas)):] {
		fmt.Fprintf(&texto, "- %s · não executada\n", etapa)
	}
	for _, proc := range op.Processos {
		fmt.Fprintf(&texto, "- %s %s · saída %d · %d ms\n", proc.Ferramenta, seguro(strings.Join(proc.Argumentos, " ")), proc.Codigo, proc.DuracaoMS)
	}
	b := op.Backup
	fmt.Fprintf(&texto, "\n## Backup\n\n%s · %s · %d bytes · %s · SHA-256 %s · verificado %t\n\n## Validação\n\n", seguro(b.Arquivo), b.Formato, b.Bytes, b.Criado.Format(time.RFC3339), b.SHA256, b.Verificado)
	for _, v := range op.Validacao {
		fmt.Fprintf(&texto, "- %s · %s — %s\n", v.Resultado, seguro(v.Item), seguro(v.Detalhe))
	}
	if op.Erro != "" {
		fmt.Fprintf(&texto, "\nFalha — %s\n", seguro(op.Erro))
	}
	_, erro := io.WriteString(saida, texto.String())
	return erro
}
