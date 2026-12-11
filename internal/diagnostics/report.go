package diagnostics

import (
	"cmp"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Private lists what must not appear in a report.
type Private struct {
	Secrets []string // stream keys, passwords, tokens
	Names   []string // the user's name, destination and scene names
	Folders []string // such as the user's home folder
}

var (
	// everything after the server of a media address may identify or authorize
	mediaURL = regexp.MustCompile(`(?i)\b(rtmps?|wss?|https?)://[^\s"']+`)
	userPath = regexp.MustCompile(`(?i)([a-z]:[\\/]+Users[\\/]+)[^\\/"'\n]+`)
	email    = regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.-]+`)
	address  = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
)

// Redact removes private data from a text.
func (p Private) Redact(text string) string {
	// longest first, so that a value containing another goes entirely
	replace := func(values []string, with string, minimum int) {
		values = slices.Clone(values)
		slices.SortFunc(values, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
		for _, v := range values {
			if len(v) >= minimum {
				text = strings.ReplaceAll(text, v, with)
			}
		}
	}
	replace(p.Secrets, "[secret]", 1)
	replace(p.Folders, "[folder]", 4)
	text = mediaURL.ReplaceAllStringFunc(text, func(u string) string {
		scheme, rest, _ := strings.Cut(u, "://")
		host, _, _ := strings.Cut(rest, "/")
		if h, _, err := net.SplitHostPort(host); err == nil && isLocal(h) {
			return scheme + "://" + host + "/[...]"
		}
		return scheme + "://[server]/[...]"
	})
	text = userPath.ReplaceAllString(text, "${1}[user]")
	text = email.ReplaceAllString(text, "[email]")
	text = address.ReplaceAllStringFunc(text, func(a string) string {
		if isLocal(a) {
			return a
		}
		return "[address]"
	})
	replace(p.Names, "[name]", 3)
	return text
}

func isLocal(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// Line is a log record.
type Line struct {
	Time                    time.Time
	Level, Message, Details string
}

// Report writes the checks and recent log records as text, redacted.
func Report(now time.Time, system string, checks []Check, log []Line, private Private) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Live Delay Controller diagnostics\n%s\n%s\n\nChecks\n", now.UTC().Format(time.RFC3339), system)
	for _, c := range checks {
		fmt.Fprintf(&b, "  %-12s %-8s %s", c.ID, c.State, c.Code)
		keys := make([]string, 0, len(c.Values))
		for k := range c.Values {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, " %s=%q", k, c.Values[k])
		}
		b.WriteByte('\n')
	}
	b.WriteString("\nRecent records\n")
	for _, l := range log {
		fmt.Fprintf(&b, "  %s %-5s %s %s\n", l.Time.UTC().Format("15:04:05"), l.Level, l.Message, l.Details)
	}
	return private.Redact(b.String())
}
