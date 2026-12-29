//go:build !windows

package main

import (
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
)

// detachFromBundle: sul Mac il programma aperto dal Finder si rilancia staccato e termina subito.
// Così un altro doppio clic riapre la finestra anche mentre il programma sta già lavorando
// (altrimenti macOS lo considera "già aperto" e non succede nulla). (Claude, 29/12/2026)
func detachFromBundle() bool {
	exe, err := os.Executable()
	if err != nil || !strings.Contains(exe, ".app/Contents/MacOS/") || os.Getenv("HAMRADAR_STACCATO") != "" {
		return false
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "HAMRADAR_STACCATO=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start() == nil
}

func notifyStop(c chan os.Signal) { signal.Notify(c, os.Interrupt, syscall.SIGTERM) }
