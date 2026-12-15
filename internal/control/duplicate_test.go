package control

import (
	"errors"
	"strings"
	"testing"
)

func TestTwoDestinationsCannotPublishTheSameStream(t *testing.T) {
	c, _, _ := newController(t)
	add := func(name, url, key string, enabled bool) error {
		_, err := c.AddPlatform(PlatformInput{Name: name, URL: url, StreamKey: key, Enabled: enabled})
		return err
	}
	if err := add("First", "rtmp://live.example.invalid/app", "key-1", true); err != nil {
		t.Fatal(err)
	}
	// the same server written another way
	err := add("Again", "rtmp://LIVE.example.invalid:1935/app/", "key-1", true)
	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), `"First"`) || strings.Contains(err.Error(), "key-1") {
		t.Fatalf("the duplicate: %v", err)
	}
	for name, err := range map[string]error{
		"another key":    add("B", "rtmp://live.example.invalid/app", "key-2", true),
		"another server": add("C", "rtmp://other.example.invalid/app", "key-1", true),
		"turned off":     add("D", "rtmp://live.example.invalid/app", "key-1", false),
	} {
		if err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
}
