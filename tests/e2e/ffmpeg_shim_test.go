package e2e

import (
	"bytes"
	"io"
	"net"
	"testing"
)

// FFmpeg in RTMP server mode answers FCPublish with a command that carries only
// its name ("onFCPublish", no transaction id), which gortmplib rejects. This
// proxy drops that single message so FFmpeg can still serve as an independent
// receiver of the media. Everything else passes through byte for byte.
var shortOnFCPublish = append(
	[]byte{0x43, 0, 0, 0, 0, 0, 0x0e, 0x14, 0x02, 0, 0x0b}, "onFCPublish"...)

func ffmpegShim(t *testing.T, server string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })

	go func() {
		client, err := ln.Accept()
		if err != nil {
			return
		}
		defer client.Close()
		upstream, err := net.Dial("tcp", server)
		if err != nil {
			return
		}
		defer upstream.Close()

		go func() {
			_, _ = io.Copy(upstream, client)
			upstream.Close()
		}()
		filterCopy(client, upstream, shortOnFCPublish)
	}()

	return ln.Addr().String()
}

// filterCopy copies src to dst, removing the first occurrence of drop.
func filterCopy(dst io.Writer, src io.Reader, drop []byte) {
	buf := make([]byte, 32<<10)
	var pending []byte
	dropped := false

	for {
		n, err := src.Read(buf)
		pending = append(pending, buf[:n]...)

		if !dropped {
			if i := bytes.Index(pending, drop); i >= 0 {
				pending = append(pending[:i], pending[i+len(drop):]...)
				dropped = true
			}
		}

		// hold back a tail that may be the start of the message to drop
		hold := 0
		if !dropped && err == nil {
			for k := min(len(pending), len(drop)-1); k >= 2; k-- {
				if bytes.HasPrefix(drop, pending[len(pending)-k:]) {
					hold = k
					break
				}
			}
		}

		if _, werr := dst.Write(pending[:len(pending)-hold]); werr != nil {
			return
		}
		pending = append(pending[:0], pending[len(pending)-hold:]...)

		if err != nil {
			return
		}
	}
}
