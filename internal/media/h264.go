package media

const naluTypeIDR = 5

// ContainsIDR reports whether an AVCC access unit (NAL units prefixed by their
// length in lengthSize bytes) holds an IDR slice. Malformed input yields false.
func ContainsIDR(au []byte, lengthSize int) bool {
	if lengthSize < 1 || lengthSize > 4 {
		return false
	}

	for len(au) > lengthSize {
		n := 0
		for _, b := range au[:lengthSize] {
			n = n<<8 | int(b)
		}
		au = au[lengthSize:]

		if n <= 0 || n > len(au) {
			return false
		}
		if au[0]&0x1F == naluTypeIDR {
			return true
		}
		au = au[n:]
	}

	return false
}
