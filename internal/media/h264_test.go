package media

import "testing"

func TestContainsIDR(t *testing.T) {
	tests := []struct {
		name       string
		au         []byte
		lengthSize int
		want       bool
	}{
		{"idr only", []byte{0, 0, 0, 2, 0x65, 0xAA}, 4, true},
		{"sei then idr", []byte{0, 0, 0, 2, 0x06, 0x01, 0, 0, 0, 1, 0x65}, 4, true},
		{"non-idr slice", []byte{0, 0, 0, 2, 0x41, 0xAA}, 4, false},
		{"two byte lengths", []byte{0, 1, 0x65}, 2, true},
		{"length beyond data", []byte{0, 0, 0, 9, 0x65}, 4, false},
		{"zero length", []byte{0, 0, 0, 0, 0x65}, 4, false},
		{"empty", nil, 4, false},
		{"invalid length size", []byte{0, 1, 0x65}, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ContainsIDR(tt.au, tt.lengthSize); got != tt.want {
				t.Errorf("ContainsIDR() = %v, want %v", got, tt.want)
			}
		})
	}
}
