package postgres

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func caminhoSistema() string           { return filepath.Join(os.Getenv("SystemRoot"), "System32") }
func configurarProcesso(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
