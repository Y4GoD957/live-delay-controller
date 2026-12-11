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

// portError explains a port that could not be opened, which is what the user
// sees when the application does not start. use is what the port is for.
func portError(language, use, address string, err error) error {
	if !errors.Is(err, wsaeADDRINUSE) && !errors.Is(err, wsaeACCES) && !errors.Is(err, syscall.EADDRINUSE) {
		return fmt.Errorf("%s %s: %w", use, address, err)
	}
	if language == "en" {
		return fmt.Errorf("The port of %s, used for %s, is taken by another program.\n\n"+
			"Another copy of Live Delay Controller, a local RTMP server or similar may be using it. "+
			"Close that program and open Live Delay Controller again. (%w)", address, use, err)
	}
	if use == "ingest" {
		use = "receber o vídeo do OBS"
	} else {
		use = "o controle local"
	}
	return fmt.Errorf("A porta de %s, usada para %s, está ocupada por outro programa.\n\n"+
		"Outra cópia do Live Delay Controller, um servidor RTMP local ou algo parecido pode estar usando essa porta. "+
		"Feche esse programa e abra o Live Delay Controller de novo. (%w)", address, use, err)
}
