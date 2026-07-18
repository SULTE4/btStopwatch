//go:build !windows

package engine

import (
	"os"
	"os/signal"
	"syscall"
)

func signalNotify(ch chan<- os.Signal) {
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}

func signalStop(ch chan<- os.Signal) {
	signal.Stop(ch)
}
