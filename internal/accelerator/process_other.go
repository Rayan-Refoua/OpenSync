//go:build !windows

package accelerator

import "os/exec"

func hideWindow(*exec.Cmd) {}
