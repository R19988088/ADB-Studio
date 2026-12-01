//go:build !windows

package adb

import "os/exec"

func prepare(cmd *exec.Cmd) {}
