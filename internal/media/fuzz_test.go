package media

import "testing"

func FuzzContainsIDR(f *testing.F) {
	f.Add([]byte{0, 0, 0, 2, 0x65, 0x88}, 4)
	f.Add([]byte{0xff, 0xff, 0xff, 0xff, 0x65}, 4)
	f.Add([]byte{1, 0x41}, 1)
	f.Fuzz(func(t *testing.T, au []byte, lengthSize int) {
		ContainsIDR(au, lengthSize)
	})
}
