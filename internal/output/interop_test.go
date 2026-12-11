package output

import (
	"bytes"
	"testing"

	"github.com/bluenviron/gortmplib/pkg/amf0"
	"github.com/bluenviron/gortmplib/pkg/bytecounter"
	"github.com/bluenviron/gortmplib/pkg/message"
	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// readCommand decodes one AMF0 command message with the given values, the way
// the publishing client reads server responses.
func readCommand(t *testing.T, values ...any) (message.Message, error) {
	t.Helper()
	body, err := amf0.Data(values).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	var wire bytes.Buffer
	counter := bytecounter.NewReadWriter(&wire)
	w := &rawmessage.Writer{BW: &wire, BCW: counter.Writer, CheckAcknowledge: true}
	w.Initialize()
	if err := w.Write(&rawmessage.Message{ChunkStreamID: 3, Type: 0x14, Body: body}); err != nil {
		t.Fatal(err)
	}
	r := &message.Reader{BR: &wire, BCR: counter.Reader}
	r.Initialize()
	return r.Read()
}

// FFmpeg's RTMP server answers FCPublish with the name alone (issue #3).
func TestAcceptsShortOnFCPublish(t *testing.T) {
	msg, err := readCommand(t, "onFCPublish")
	if err != nil {
		t.Fatalf("rejected: %v", err)
	}
	if cmd, ok := msg.(*message.CommandAMF0); !ok || cmd.Name != "onFCPublish" {
		t.Fatalf("got %#v", msg)
	}
}

func TestStillRejectsOtherShortCommands(t *testing.T) {
	for _, values := range [][]any{{"_result"}, {"onStatus"}, {"onFCPublish", float64(1)}, {float64(1)}} {
		if _, err := readCommand(t, values...); err == nil {
			t.Errorf("accepted %v", values)
		}
	}
}
