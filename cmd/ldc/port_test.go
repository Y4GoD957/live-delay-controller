package main

import (
	"net"
	"strings"
	"testing"
)

func TestTakenPortIsExplained(t *testing.T) {
	first, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	address := first.Addr().String()
	_, err = net.Listen("tcp", address)
	if err == nil {
		t.Skip("this system lets a port be taken twice")
	}
	for language, want := range map[string]string{"pt-BR": "ocupada por outro programa", "en": "taken by another program"} {
		if got := portError(language, "ingest", address, err).Error(); !strings.Contains(got, want) || !strings.Contains(got, address) {
			t.Errorf("%s: %s", language, got)
		}
	}
}
