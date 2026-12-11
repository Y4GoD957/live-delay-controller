module github.com/Y4GoD957/live-delay-controller

go 1.26.0

toolchain go1.27.5

// local patch for RTMP interoperability, see third_party/gortmplib/PATCH.md
replace github.com/bluenviron/gortmplib => ./third_party/gortmplib

require (
	github.com/abema/go-mp4 v1.7.4
	github.com/bluenviron/gortmplib v1.0.7
	github.com/bluenviron/mediacommon/v2 v2.10.1
	github.com/coder/websocket v1.8.16
	github.com/danieljoos/wincred v1.2.3
	github.com/jchv/go-webview2 v0.0.0-20260205173254-56598839c808
	golang.org/x/image v0.49.0
	golang.org/x/sys v0.51.0
)

require (
	github.com/google/uuid v1.6.0 // indirect
	github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1 // indirect
	golang.org/x/text v0.45.0 // indirect
)
