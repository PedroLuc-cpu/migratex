package postgres

import "golang.org/x/sys/windows"

func livre(pasta string) (int64, error) {
	nome, erro := windows.UTF16PtrFromString(pasta)
	if erro != nil {
		return 0, erro
	}
	var bytes uint64
	erro = windows.GetDiskFreeSpaceEx(nome, &bytes, nil, nil)
	return int64(bytes), erro
}
