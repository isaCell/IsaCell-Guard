//go:build !windows

package main

import (
	"fmt"
	"os/exec"
)

func hide(*exec.Cmd) {}

func openWindow(url string) { fmt.Println("Abre:", url) }
