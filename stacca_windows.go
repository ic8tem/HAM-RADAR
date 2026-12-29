package main

import (
	"os"
	"os/signal"
)

func detachFromBundle() bool { return false }

func notifyStop(c chan os.Signal) { signal.Notify(c, os.Interrupt) }
