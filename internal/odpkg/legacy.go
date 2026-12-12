package odpkg

import (
	"crypto/sha1"
	"encoding/binary"
	"math/bits"
	"unicode/utf8"
)

// starOfficeSHA1 is the SHA-1 of StarOffice and OpenOffice.org (sal's
// rtl_digest_SHA1), which LibreOffice keeps to open the files they wrote
// (LibreOffice bug tdf#114939; sal/rtl/digest.cxx, endSHA). It differs
// from SHA-1 for data whose length modulo 64 is 52 to 55: the length then
// fits in the last block, but the digest pads that block with zeros
// instead, and puts the length in a block of its own after it. For every
// other length it is SHA-1.
func starOfficeSHA1(data []byte) [sha1.Size]byte {
	if r := len(data) % 64; r < 52 || r > 55 {
		return sha1.Sum(data)
	}
	h := [5]uint32{0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476, 0xc3d2e1f0}
	n := len(data) - len(data)%64
	for i := 0; i < n; i += 64 {
		sha1Block(&h, data[i:i+64])
	}
	var last [64]byte
	copy(last[:], data[n:])
	last[len(data)-n] = 0x80
	sha1Block(&h, last[:])
	clear(last[:])
	binary.BigEndian.PutUint64(last[56:], uint64(len(data))<<3)
	sha1Block(&h, last[:])
	var sum [sha1.Size]byte
	for i, v := range h {
		binary.BigEndian.PutUint32(sum[4*i:], v)
	}
	return sum
}

// sha1Block is SHA-1's compression function (FIPS 180-4, section 6.1.2)
// over one block of 64 bytes.
func sha1Block(h *[5]uint32, p []byte) {
	var w [80]uint32
	for i := range 16 {
		w[i] = binary.BigEndian.Uint32(p[4*i:])
	}
	for i := 16; i < 80; i++ {
		w[i] = bits.RotateLeft32(w[i-3]^w[i-8]^w[i-14]^w[i-16], 1)
	}
	a, b, c, d, e := h[0], h[1], h[2], h[3], h[4]
	for i := range 80 {
		var f, k uint32
		switch {
		case i < 20:
			f, k = b&c|^b&d, 0x5a827999
		case i < 40:
			f, k = b^c^d, 0x6ed9eba1
		case i < 60:
			f, k = b&c|b&d|c&d, 0x8f1bbcdc
		default:
			f, k = b^c^d, 0xca62c1d6
		}
		t := bits.RotateLeft32(a, 5) + f + e + k + w[i]
		a, b, c, d, e = t, a, bits.RotateLeft32(b, 30), c, d
	}
	h[0] += a
	h[1] += b
	h[2] += c
	h[3] += d
	h[4] += e
}

// cp1252High maps the bytes 0x80 to 0x9F of Windows-1252 to the
// characters they stand for; 0 marks the five bytes it does not define.
var cp1252High = [32]rune{
	0x20AC, 0, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017D, 0,
	0, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0, 0x017E, 0x0178,
}

// windows1252 encodes s in Windows-1252, the encoding OpenOffice.org 1
// gave a password before taking its digest. A character Windows-1252
// does not have becomes "?", as a conversion to it writes by default.
func windows1252(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r == utf8.RuneError:
			out = append(out, '?')
		case r < 0x80 || r >= 0xA0 && r <= 0xFF:
			out = append(out, byte(r))
		default:
			b := byte('?')
			for i, c := range cp1252High {
				if c != 0 && c == r {
					b = byte(0x80 + i)
					break
				}
			}
			out = append(out, b)
		}
	}
	return out
}
