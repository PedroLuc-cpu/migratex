package studio

import (
	"errors"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func silencioso(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}
func livreLocal(p string) (int64, error) {
	raiz, e := windows.UTF16PtrFromString(p)
	if e != nil {
		return 0, e
	}
	var livre uint64
	e = windows.GetDiskFreeSpaceEx(raiz, &livre, nil, nil)
	return int64(livre), e
}

// Cria o servidor suspenso para impedir que filhos escapem dos limites antes da associação.
func iniciarServidor(c *exec.Cmd) (func(), error) {
	job, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			windows.CloseHandle(job)
		}
	}()
	var limites windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limites.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS | windows.JOB_OBJECT_LIMIT_JOB_MEMORY
	limites.BasicLimitInformation.ActiveProcessLimit = 128
	limites.JobMemoryLimit = 2 << 30
	if _, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limites)), uint32(unsafe.Sizeof(limites))); e != nil {
		return nil, e
	}
	var token, restrito windows.Token
	if e = windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY|windows.TOKEN_ASSIGN_PRIMARY, &token); e != nil {
		return nil, e
	}
	defer token.Close()
	criar := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")
	if r, _, erro := criar.Call(uintptr(token), 1, 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(&restrito))); r == 0 {
		return nil, erro
	}
	defer restrito.Close()
	var pi windows.ProcessInformation
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	exe, _ := windows.UTF16PtrFromString(c.Path)
	args, _ := windows.UTF16PtrFromString(windows.ComposeCommandLine(c.Args))
	dir, _ := windows.UTF16PtrFromString(c.Dir)
	var env []uint16
	for _, s := range c.Env {
		v, e := windows.UTF16FromString(s)
		if e != nil {
			return nil, e
		}
		env = append(env, v...)
	}
	env = append(env, 0)
	if e = windows.CreateProcessAsUser(restrito, exe, args, nil, nil, false, windows.CREATE_NO_WINDOW|windows.CREATE_SUSPENDED|windows.CREATE_UNICODE_ENVIRONMENT, &env[0], dir, &si, &pi); e != nil {
		return nil, e
	}
	defer windows.CloseHandle(pi.Thread)
	defer windows.CloseHandle(pi.Process)
	if e = windows.AssignProcessToJobObject(job, pi.Process); e != nil {
		windows.TerminateProcess(pi.Process, 1)
		return nil, e
	}
	if _, e = windows.ResumeThread(pi.Thread); e != nil {
		return nil, errors.New("falha ao iniciar processo restrito")
	}
	ok = true
	return func() { windows.CloseHandle(job) }, nil
}
