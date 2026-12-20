//go:build !linux

package main

import "os/exec"

func childPolicy(cmd *exec.Cmd) {}
