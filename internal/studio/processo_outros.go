//go:build !windows

package studio

import (
	"errors"
	"os/exec"
)

func silencioso(*exec.Cmd)                      {}
func livreLocal(string) (int64, error)          { return 0, errors.ErrUnsupported }
func iniciarServidor(*exec.Cmd) (func(), error) { return nil, errors.ErrUnsupported }
