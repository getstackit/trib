//go:build !linux

package engine

import "syscall"

func readAs(*syscall.Credential) {}
