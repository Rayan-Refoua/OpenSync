//go:build !windows

package mediatools

import "os/exec"

func hideProcess(*exec.Cmd) {}
