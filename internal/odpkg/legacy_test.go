package odpkg

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"testing"
)

// The SHA-1 of StarOffice differs from SHA-1 for lengths modulo 64 of 52
// to 55 alone. The two digests below were computed by a separate
// implementation of sal's endSHA, written for this test from LibreOffice's
// sal/rtl/digest.cxx.
func TestStarOfficeSHA1(t *testing.T) {
	for n := range 300 {
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(i*7 + 3)
		}
		so, std := starOfficeSHA1(data), sha1.Sum(data)
		if want := n%64 >= 52 && n%64 <= 55; (so != std) != want {
			t.Errorf("length %d: differs from SHA-1 %v, want %v", n, so != std, want)
		}
	}
	seq := make([]byte, 52)
	for i := range seq {
		seq[i] = byte(i)
	}
	for _, c := range []struct {
		data []byte
		want string
	}{
		{[]byte("1012345678901234567890123456789012345678901234567890"), "90a461ee9cc69cedaeb25c2dc5cc62544ebd5241"},
		{seq, "99ddffc1e23de1fca42d5cb85043645b9406491b"},
	} {
		got := starOfficeSHA1(c.data)
		if hex.EncodeToString(got[:]) != c.want {
			t.Errorf("%q: %x, want %s", c.data, got, c.want)
		}
	}
}

func TestWindows1252(t *testing.T) {
	for in, want := range map[string]string{
		"abc":      "abc",
		"été":      "\xe9t\xe9",
		"€‘’œŸ":    "\x80\x91\x92\x9c\x9f",
		"漢x\u0081": "?x?",
	} {
		if got := string(windows1252(in)); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// legacyMember encrypts data, raw-deflated, with AES-256-CBC as a member
// whose manifest names a SHA-1 start key and a SHA1/1K checksum, its key
// made from start and its checksum taken with the SHA-1 of StarOffice
// when so is set. It returns the package.
func legacyMember(t *testing.T, start []byte, so bool, data []byte, iter int) []byte {
	t.Helper()
	// One final stored block (RFC 1951, section 3.2.4), written here:
	// the cases depend on its exact length, and compress/flate's stored
	// output is not the same in every Go release (the case of 52 bytes
	// failed with Go 1.26).
	pt := append([]byte{1, byte(len(data)), byte(len(data) >> 8), ^byte(len(data)), ^byte(len(data) >> 8)}, data...)
	salt := []byte("0123456789abcdef")
	iv := make([]byte, aes.BlockSize)
	key, err := pbkdf2.Key(sha1.New, string(start), salt, iter, 32)
	if err != nil {
		t.Fatal(err)
	}
	var sum []byte
	if so {
		s := starOfficeSHA1(pt[:min(len(pt), 1024)])
		sum = s[:]
	} else {
		s := sha1.Sum(pt[:min(len(pt), 1024)])
		sum = s[:]
	}
	pad := aes.BlockSize - len(pt)%aes.BlockSize
	padded := append(bytes.Clone(pt), bytes.Repeat([]byte{byte(pad)}, pad)...)
	block, _ := aes.NewCipher(key)
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, padded)
	enc := fmt.Sprintf(`<manifest:encryption-data manifest:checksum-type="SHA1/1K" manifest:checksum="%s">`+
		`<manifest:algorithm manifest:algorithm-name="http://www.w3.org/2001/04/xmlenc#aes256-cbc" manifest:initialisation-vector="%s"/>`+
		`<manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:key-size="32" manifest:iteration-count="%d" manifest:salt="%s"/></manifest:encryption-data>`,
		base64.StdEncoding.EncodeToString(sum), base64.StdEncoding.EncodeToString(iv), iter, base64.StdEncoding.EncodeToString(salt))
	return encPackage(t, enc, ct)
}

// A member that the key and checksum the manifest names do not open is
// tried as LibreOffice tries it, and opens; each way is counted.
func TestLegacyKeys(t *testing.T) {
	long := "1012345678901234567890123456789012345678901234567890" // 52 bytes
	so := func(b []byte) []byte { s := starOfficeSHA1(b); return s[:] }
	sha256Key := sha256.Sum256([]byte("pass"))
	// Stored data of 47 bytes deflate to 52 (5 bytes of block header).
	short := bytes.Repeat([]byte("x"), 47)
	text := bytes.Repeat([]byte("legacy "), 300)
	cases := []struct {
		name, pw string
		start    []byte
		so       bool
		data     []byte
		want     Legacy
	}{
		{"start key of a 52-byte password", long, so([]byte(long)), true, text, LegacySHA1},
		{"checksum of 52 bytes", "pass", so([]byte("pass")), true, short, LegacySHA1},
		{"SHA-256 start key", "pass", sha256Key[:], false, text, LegacySHA256},
		{"Windows-1252 password", "été", so([]byte("\xe9t\xe9")), true, text, LegacyWindows1252},
		{"as declared", "pass", so([]byte("pass")), false, text, asDeclared},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data := legacyMember(t, c.start, c.so, c.data, 10)
			p, err := Open(bytes.NewReader(data), int64(len(data)), Limits{MaxDecodedBytes: 1 << 20, MaxMembers: 16})
			if err != nil {
				t.Fatal(err)
			}
			p.SetPassword(c.pw)
			for range 2 { // the second time with the key found
				rc, err := p.Open("content.xml")
				if err != nil {
					t.Fatalf("Open: %v", err)
				}
				got, err := io.ReadAll(rc)
				rc.Close()
				if err != nil || !bytes.Equal(got, c.data) {
					t.Fatalf("read %d bytes, %v; want %d", len(got), err, len(c.data))
				}
			}
			for l := LegacySHA1; l < numLegacy; l++ {
				want := int64(0)
				if l == c.want {
					want = 1
				}
				if got := p.LegacyMembers(l); got != want {
					t.Errorf("LegacyMembers(%d) = %d, want %d", l, got, want)
				}
			}
		})
	}
}

// A wrong password is still ErrWrongPassword after the retries, and a key
// one way gives that another already gave is not derived again: for an
// ASCII password of fewer than 52 bytes, the declared key and the SHA-256
// one alone; a password of 52 bytes adds the StarOffice key, and one not
// in ASCII the key of its Windows-1252 bytes.
func TestLegacyRetryWork(t *testing.T) {
	const iter = 10
	data := legacyMember(t, []byte("whatever"), false, []byte("text"), iter)
	for _, c := range []struct {
		pw   string
		work int64
	}{{"wrong", 2 * iter}, {"wrông", 3 * iter}, {"1012345678901234567890123456789012345678901234567890", 3 * iter}, {"1012345678901234567890123456789012345678901234567890é", 4 * iter}} {
		p, err := Open(bytes.NewReader(data), int64(len(data)), Limits{MaxDecodedBytes: 1 << 20, MaxMembers: 16})
		if err != nil {
			t.Fatal(err)
		}
		p.SetPassword(c.pw)
		if _, err := p.Open("content.xml"); !errors.Is(err, ErrWrongPassword) {
			t.Errorf("%q: %v, want ErrWrongPassword", c.pw, err)
		}
		if got := p.kdfWork.Load(); got != c.work {
			t.Errorf("%q: %d PBKDF2 iterations, want %d", c.pw, got, c.work)
		}
	}
	// The retries are charged to the package's cap: one that would pass
	// it is not made.
	p, err := Open(bytes.NewReader(data), int64(len(data)), Limits{MaxDecodedBytes: 1 << 20, MaxMembers: 16})
	if err != nil {
		t.Fatal(err)
	}
	p.SetPassword("wrong")
	p.kdfWork.Store(maxPackageIterations - iter)
	if _, err := p.Open("content.xml"); !errors.Is(err, ErrWork) {
		t.Errorf("retry past the package's cap: %v, want ErrWork", err)
	}
}
