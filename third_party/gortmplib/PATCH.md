# Local patch

Copy of `github.com/bluenviron/gortmplib` v1.0.7 (MIT, see `LICENSE`) without its
tests and examples, with one change:

- `pkg/message/msg_command_amf0.go`: accept an `onFCPublish` command that carries
  only its name. FFmpeg in RTMP server mode sends it, without the transaction id
  and command object the specification requires, and the unpatched client closes
  the connection. Every other short command is still rejected.

Reproduced by `internal/output/interop_test.go` and the FFmpeg destination in
`tests/e2e`. No streaming platform is known to send this message.

When updating the library, drop this copy if upstream accepts the message,
otherwise copy the new version and reapply the change.
