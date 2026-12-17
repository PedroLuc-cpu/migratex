//go:build unix

package postgres

import (
	"os/exec"
	"syscall"
)

func caminhoSistema() string { return "/usr/bin:/bin" }
func configurarProcesso(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
