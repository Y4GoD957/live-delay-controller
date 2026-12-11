package api

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Y4GoD957/live-delay-controller/internal/update"
)

func TestUpdateRefusalsAreNamed(t *testing.T) {
	u := update.New(update.Options{Current: "0.1.0"})
	for err, want := range map[error]string{
		update.ErrBusy:        "409 busy",
		update.ErrNotReady:    "409 notReady",
		update.ErrUnsupported: "400 unsupported",
		fmt.Errorf("%w: the file changed", update.ErrChecksum): "500 checksum",
	} {
		w := httptest.NewRecorder()
		reply(w, u, err)
		if got := fmt.Sprint(w.Code); !strings.HasPrefix(want, got) || !strings.Contains(w.Body.String(), strings.Fields(want)[1]) {
			t.Errorf("%v: %s %s, want %s", errors.Unwrap(err), got, w.Body.String(), want)
		}
	}
}
