package migration

import "time"

const formatoVersao = "20060102150405"

func versaoValida(versao string) bool {
	_, erro := time.Parse(formatoVersao, versao)
	return erro == nil && len(versao) == len(formatoVersao)
}
