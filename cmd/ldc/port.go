package main

import (
	"errors"
	"fmt"
	"syscall"
)

// Windows socket errors for a port that cannot be taken.
const (
	wsaeACCES     = syscall.Errno(10013) // reserved by the system or another program
	wsaeADDRINUSE = syscall.Errno(10048)
)

// explained is an error worded for the person reading the message box.
type explained struct {
	message string
	err     error
}

func (e explained) Error() string { return e.message + " (" + e.err.Error() + ")" }

func (e explained) Unwrap() error { return e.err }

// portError explains a port that could not be opened, which is what the user
// sees when the application does not start. use is what the port is for.
func portError(language, use, address string, err error) error {
	if !errors.Is(err, wsaeADDRINUSE) && !errors.Is(err, wsaeACCES) && !errors.Is(err, syscall.EADDRINUSE) {
		return fmt.Errorf("%s %s: %w", use, address, err)
	}
	if language == "en" {
		return explained{fmt.Sprintf("The port of %s, used for %s, is taken by another program.\n\n"+
			"Another copy of Live Delay Controller, a local RTMP server or similar may be using it. "+
			"Close that program and open Live Delay Controller again.", address, use), err}
	}
	if use == "ingest" {
		use = "receber o vídeo do OBS"
	} else {
		use = "o controle local"
	}
	return explained{fmt.Sprintf("A porta de %s, usada para %s, está ocupada por outro programa.\n\n"+
		"Outra cópia do Live Delay Controller, um servidor RTMP local ou algo parecido pode estar usando essa porta. "+
		"Feche esse programa e abra o Live Delay Controller de novo.", address, use), err}
}
