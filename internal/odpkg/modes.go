package odpkg

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-fast-docs/go-fast-odf/internal/argon2"
	"github.com/go-fast-docs/go-fast-odf/internal/blowfish"
)

// Limits on Argon2id. Memory is in KiB, as the manifest gives it; the
// work of a derivation is its memory times its passes. They are variables
// only so that the fuzz test can lower them.
var (
	MaxArgonMemory           = 1 << 18 // 256 MiB
	MaxArgonIterations       = 64
	MaxArgonLanes            = 64
	maxArgonWork       int64 = 1 << 20 // KiB-passes: 256 MiB four times over, 1 GiB
	maxPackageArgon    int64 = 2 << 20 // two such keys in all
)

// checkArgon checks the Argon2id parameters of a manifest entry.
func checkArgon(e *Encryption) error {
	switch {
	case e.ArgonMemory < 1 || e.ArgonIterates < 1 || e.ArgonLanes < 1 || e.ArgonMemory < 8*e.ArgonLanes:
		return fmt.Errorf("%w: Argon2id parameters: %d KiB, %d passes, %d lanes", ErrDamaged, e.ArgonMemory, e.ArgonIterates, e.ArgonLanes)
	case e.ArgonMemory > MaxArgonMemory:
		return fmt.Errorf("%w: Argon2id memory %d KiB, limit %d", ErrWork, e.ArgonMemory, MaxArgonMemory)
	case e.ArgonIterates > MaxArgonIterations:
		return fmt.Errorf("%w: Argon2id passes %d, limit %d", ErrWork, e.ArgonIterates, MaxArgonIterations)
	case e.ArgonLanes > MaxArgonLanes:
		return fmt.Errorf("%w: Argon2id lanes %d, limit %d", ErrWork, e.ArgonLanes, MaxArgonLanes)
	case int64(e.ArgonMemory)*int64(e.ArgonIterates) > maxArgonWork:
		return fmt.Errorf("%w: Argon2id memory times passes is %d KiB, limit %d", ErrWork, int64(e.ArgonMemory)*int64(e.ArgonIterates), maxArgonWork)
	}
	return nil
}

// argonKey derives a key with Argon2id from the start key.
func (p *Package) argonKey(c *cipherSpec, start []byte) ([]byte, error) {
	e := c.enc
	if p.work().argonWork.Add(int64(e.ArgonMemory)*int64(e.ArgonIterates)) > maxPackageArgon {
		return nil, fmt.Errorf("%w: the members ask for more Argon2id work than %d KiB-passes in all", ErrWork, maxPackageArgon)
	}
	k, err := argon2.IDKeyContext(p.context(), start, c.salt, nil, nil, uint32(e.ArgonIterates), uint32(e.ArgonMemory), uint32(e.ArgonLanes), uint32(c.keySize))
	if err != nil {
		if !errors.Is(err, argon2.ErrParams) {
			return nil, err // the context's error
		}
		return nil, fmt.Errorf("%w: %v", ErrDamaged, err)
	}
	return k, nil
}

// stopped returns ctx's error, or context.DeadlineExceeded once ctx's
// deadline has passed: ctx.Err() says so only once the deadline's timer
// has run, which a busy machine can put off.
func stopped(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d, ok := ctx.Deadline(); ok && !time.Now().Before(d) {
		return context.DeadlineExceeded
	}
	return nil
}

// blowfishCFB decrypts Blowfish in 64-bit CFB mode.
func blowfishCFB(key, iv, ct []byte) ([]byte, error) {
	c, err := blowfish.New(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDamaged, err)
	}
	return c.DecryptCFB(iv, ct), nil
}
