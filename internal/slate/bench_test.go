package slate

import (
	"testing"
	"time"
)

// BenchmarkScreen measures producing the screen at 1080p60, which is the only
// media the application creates.
func BenchmarkScreen(b *testing.B) {
	for _, size := range []struct {
		name          string
		width, height int
	}{{"720p", 1280, 720}, {"1080p", 1920, 1080}, {"1440p", 2560, 1440}} {
		b.Run(size.name, func(b *testing.B) {
			s, err := New(DefaultStyle(), source(size.width, size.height, 100, 2), time.Second/60)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			bytes, i := 0, 0
			for b.Loop() {
				// the countdown advances once per second of video
				packet := s.Video(120*time.Second - time.Duration(i)*time.Second/60)
				bytes += len(packet.Data)
				i++
			}
			b.ReportMetric(float64(bytes)/float64(i)*60*8/1e6, "Mbps@60")
		})
	}
}
