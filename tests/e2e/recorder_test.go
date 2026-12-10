package e2e

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/abema/go-mp4"
	"github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/message"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

type hash = [sha256.Size]byte

type received struct {
	kind     media.Kind
	dts      time.Duration
	hash     hash
	at       time.Time
	keyframe bool
}

// recorder is a minimal RTMP server that records everything published to it.
type recorder struct {
	t          *testing.T
	ln         net.Listener
	stallAfter int // stop reading after this many packets; 0 never stalls
	released   chan struct{}

	mu       sync.Mutex
	sessions int
	closed   int
	packets  []received
	conn     net.Conn
	flv      bytes.Buffer // everything received, including configuration changes
}

// tag appends an FLV tag. The caller holds r.mu.
func (r *recorder) tag(kind byte, ts time.Duration, body []byte) {
	if r.flv.Len() == 0 {
		r.flv.Write([]byte{'F', 'L', 'V', 1, 5, 0, 0, 0, 9, 0, 0, 0, 0})
	}
	ms := uint32(ts.Milliseconds())
	n := len(body)
	r.flv.Write([]byte{kind, byte(n >> 16), byte(n >> 8), byte(n), byte(ms >> 16), byte(ms >> 8), byte(ms), byte(ms >> 24), 0, 0, 0})
	r.flv.Write(body)
	r.flv.Write(binary.BigEndian.AppendUint32(nil, uint32(n+11)))
}

func (r *recorder) record(t *testing.T, msg message.Message) {
	r.mu.Lock()
	defer r.mu.Unlock()

	switch m := msg.(type) {
	case *message.Video:
		cts := uint32(m.PTSDelta.Milliseconds())
		body := []byte{byte(m.FrameType)<<4 | m.Codec, byte(m.PacketType), byte(cts >> 16), byte(cts >> 8), byte(cts)}
		if m.PacketType == message.VideoPacketTypeConfig {
			var avcc bytes.Buffer
			if _, err := mp4.Marshal(&avcc, m.AVCConfig, mp4.Context{}); err != nil {
				t.Errorf("marshal avcC: %v", err)
				return
			}
			body = append(body, avcc.Bytes()...)
		} else {
			body = append(body, m.AU...)
		}
		r.tag(9, m.DTS, body)

	case *message.Audio:
		body := []byte{0xaf, byte(m.AACType)}
		if m.AACType == message.AudioAACTypeConfig {
			config, err := m.AACConfig.Marshal()
			if err != nil {
				t.Errorf("marshal audio config: %v", err)
				return
			}
			body = append(body, config...)
		} else {
			body = append(body, m.AU...)
		}
		r.tag(8, m.DTS, body)
	}
}

// save writes the recording as an FLV file and returns its path.
func (r *recorder) save(t *testing.T) string {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	path := filepath.Join(t.TempDir(), "recorded.flv")
	if err := os.WriteFile(path, r.flv.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newRecorder(t *testing.T, addr string) *recorder {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("recorder listen: %v", err)
	}
	return serveRecorder(t, ln, 0)
}

func serveRecorder(t *testing.T, ln net.Listener, stallAfter int) *recorder {
	t.Helper()
	r := &recorder{t: t, ln: ln, stallAfter: stallAfter, released: make(chan struct{})}
	t.Cleanup(func() {
		close(r.released)
		r.close()
	})

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go r.handle(conn)
		}
	}()
	return r
}

func (r *recorder) url() string {
	return "rtmp://" + r.ln.Addr().String() + "/live"
}

// close stops listening and drops the current publisher, like a platform outage.
func (r *recorder) close() {
	r.ln.Close()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn != nil {
		r.conn.Close()
	}
}

func (r *recorder) snapshot() (sessions, closed int, packets []received) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions, r.closed, append([]received(nil), r.packets...)
}

func (r *recorder) handle(conn net.Conn) {
	defer conn.Close()

	sc := &gortmplib.ServerConn{RW: conn}
	if sc.Initialize() != nil || sc.AcceptConn() != nil || !sc.Publish || sc.AcceptAction() != nil {
		return
	}

	r.mu.Lock()
	r.sessions++
	r.conn = conn
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.closed++
		r.mu.Unlock()
	}()

	for {
		if r.stallAfter > 0 {
			if _, _, packets := r.snapshot(); len(packets) >= r.stallAfter {
				<-r.released // keep the connection open without reading
				return
			}
		}
		msg, err := sc.Read()
		if err != nil {
			return
		}

		r.record(r.t, msg)

		var p received
		switch m := msg.(type) {
		case *message.Video:
			if m.PacketType != message.VideoPacketTypeAU {
				continue
			}
			p = received{kind: media.KindVideo, dts: m.DTS, hash: sha256.Sum256(m.AU),
				keyframe: m.FrameType == message.VideoFrameTypeKeyFrame}
		case *message.Audio:
			if m.AACType != message.AudioAACTypeAU {
				continue
			}
			p = received{kind: media.KindAudio, dts: m.DTS, hash: sha256.Sum256(m.AU)}
		default:
			continue
		}
		p.at = time.Now()

		r.mu.Lock()
		r.packets = append(r.packets, p)
		r.mu.Unlock()
	}
}

// testCertificate returns a throwaway server certificate for 127.0.0.1 and a
// client configuration that trusts only it.
func testCertificate(t *testing.T) (server, client *tls.Config) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "e2e test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}},
		&tls.Config{RootCAs: roots}
}
