// Package output publishes the delayed stream to RTMP/RTMPS destinations.
package output

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Destination is one streaming target.
type Destination struct {
	ID        string
	Name      string
	URL       string // rtmp(s)://host[:port]/app, without the stream key
	StreamKey string // secret: never log or serialize
	Enabled   bool
	Vertical  bool // takes the second video instead of the main one
}

// Validate checks the destination without revealing the stream key.
func (d Destination) Validate() error {
	if d.ID == "" {
		return errors.New("destination id is required")
	}
	if strings.TrimSpace(d.Name) == "" {
		return errors.New("destination name is required")
	}
	_, err := d.target()
	return err
}

// target builds the URL the RTMP client expects: the stream key travels in the
// fragment.
func (d Destination) target() (*url.URL, error) {
	u, err := url.Parse(d.URL)
	if err != nil {
		// the parse error quotes the input, which may hold a pasted key
		return nil, errors.New("invalid destination URL")
	}
	if u.Scheme != "rtmp" && u.Scheme != "rtmps" {
		return nil, fmt.Errorf("destination URL must start with rtmp:// or rtmps://")
	}
	if u.Host == "" || strings.Trim(u.Path, "/") == "" {
		return nil, errors.New("destination URL needs a host and an application path")
	}
	if u.Fragment != "" {
		return nil, errors.New("destination URL must not contain a fragment")
	}
	u.Fragment = d.StreamKey
	return u, nil
}

// redact removes the stream key from text that may leave the process.
func (d Destination) redact(s string) string {
	if d.StreamKey == "" {
		return s
	}
	s = strings.ReplaceAll(s, d.StreamKey, "***")
	// servers may echo the key without its query parameters
	if base, _, found := strings.Cut(d.StreamKey, "?"); found && base != "" {
		s = strings.ReplaceAll(s, base, "***")
	}
	return s
}
