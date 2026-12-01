package main

import (
	"os/exec"
	"syscall"
)

func childPolicy(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL} }
