package addons

import (
	"crypto/sha512"
	"encoding/hex"
	"io"
)

func white(b byte) bool { return b == 9 || b == 10 || b == 13 || b == 32 }

// Describe reads a file twice, without keeping it in memory, and returns what
// both sites recognise it by.
//
// CurseForge's fingerprint is MurmurHash2 with seed 1 over everything except
// whitespace. That is widely known, but not in their documentation.
func Describe(r io.ReadSeeker) (Installed, error) {
	sum := sha512.New()
	buf := make([]byte, 128<<10)
	n := uint32(0)
	each := func(f func([]byte)) error {
		if _, err := r.Seek(0, io.SeekStart); err != nil {
			return err
		}
		for {
			k, err := r.Read(buf)
			f(buf[:k])
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
		}
	}
	err := each(func(b []byte) {
		sum.Write(b)
		for _, c := range b {
			if !white(c) {
				n++
			}
		}
	})
	if err != nil {
		return Installed{}, err
	}
	const m = 0x5bd1e995
	h, k, shift := 1^n, uint32(0), uint(0)
	err = each(func(b []byte) {
		for _, c := range b {
			if white(c) {
				continue
			}
			k |= uint32(c) << shift
			if shift += 8; shift == 32 {
				k *= m
				k ^= k >> 24
				k *= m
				h = h*m ^ k
				k, shift = 0, 0
			}
		}
	})
	if err != nil {
		return Installed{}, err
	}
	if shift > 0 {
		h = (h ^ k) * m
	}
	h ^= h >> 13
	h *= m
	h ^= h >> 15
	return Installed{hex.EncodeToString(sum.Sum(nil)), h}, nil
}
