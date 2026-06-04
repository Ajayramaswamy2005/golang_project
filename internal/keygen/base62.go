package keygen

import (
	"errors"
	"strings"
)

const (
	alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	base     = int64(len(alphabet))
)

// Encode converts a 64-bit integer ID into a Base62 string.
func Encode(num int64) string {
	if num == 0 {
		return string(alphabet[0])
	}

	var sb strings.Builder
	n := num
	for n > 0 {
		rem := n % base
		sb.WriteByte(alphabet[rem])
		n = n / base
	}

	// Reverse the bytes to get the proper Base62 representation
	bytes := []byte(sb.String())
	for i, j := 0, len(bytes)-1; i < j; i, j = i+1, j-1 {
		bytes[i], bytes[j] = bytes[j], bytes[i]
	}
	return string(bytes)
}

// Decode parses a Base62 string back into a 64-bit integer ID.
func Decode(str string) (int64, error) {
	var num int64
	for i := 0; i < len(str); i++ {
		char := str[i]
		idx := strings.IndexByte(alphabet, char)
		if idx == -1 {
			return 0, errors.New("invalid base62 character")
		}
		num = num*base + int64(idx)
	}
	return num, nil
}
