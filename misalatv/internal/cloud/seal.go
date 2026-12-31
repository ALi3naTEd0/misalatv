package cloud

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
)

// A copy kept in the account is sealed here, on your computer, with a key
// made from your recovery code; misala.tv only ever holds the sealed bytes.
// The code is random (118 bits), so no slow password hash is needed.
//
//	magic (8) | salt (32) | nonce (12) | AES-256-GCM(gzip(database))
//
// The salt gives each copy a key of its own.

const (
	sealMagic = "MISALA1\n"
	saltSize  = 32
	// no 0/O, 1/I/L: written by hand without mistakes (the Worker's too)
	codeLetters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	codeRandom  = 24 // and one more that checks them
	maxOpened   = 512 << 20
)

var (
	// ErrCode: what was typed is not a recovery code (a slip while typing).
	ErrCode = errors.New("that is not a recovery code: look for a mistyped letter")
	// ErrWrongCode: a real code, of another copy.
	ErrWrongCode = errors.New("that code does not open this copy")
	// ErrDamaged: not a copy this version can read.
	ErrDamaged = errors.New("this copy cannot be read")
)

// NewCode makes a recovery code: ABCDE-FGHJK-MNPQR-STUVW-XYZ23.
func NewCode() (string, error) {
	b := make([]byte, codeRandom)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeLetters))))
		if err != nil {
			return "", err
		}
		b[i] = codeLetters[n.Int64()]
	}
	return groups(string(b) + string(checkLetter(string(b)))), nil
}

func groups(s string) string {
	var out []string
	for ; len(s) > 5; s = s[5:] {
		out = append(out, s[:5])
	}
	return strings.Join(append(out, s), "-")
}

// checkLetter catches one wrong letter, or two swapped (31 is prime, and
// each place weighs differently).
func checkLetter(s string) byte {
	sum := 0
	for i := range len(s) {
		sum += (i + 1) * strings.IndexByte(codeLetters, s[i])
	}
	return codeLetters[sum%len(codeLetters)]
}

// ReadCode is a code as typed (any case, with or without dashes), written
// the one way it is kept.
func ReadCode(typed string) (string, error) {
	s := strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, strings.ToUpper(typed))
	if len(s) != codeRandom+1 {
		return "", ErrCode
	}
	for i := range len(s) {
		if strings.IndexByte(codeLetters, s[i]) < 0 {
			return "", ErrCode
		}
	}
	if checkLetter(s[:codeRandom]) != s[codeRandom] {
		return "", ErrCode
	}
	return groups(s), nil
}

func sealer(code string, salt []byte) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, []byte(strings.ReplaceAll(code, "-", "")), salt, "misala.tv copy 1", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Seal compresses what write writes and seals it with the code.
func Seal(code string, write func(io.Writer) error) ([]byte, error) {
	code, err := ReadCode(code)
	if err != nil {
		return nil, err
	}
	var plain bytes.Buffer
	z, _ := gzip.NewWriterLevel(&plain, gzip.BestCompression)
	if err := write(z); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	head := make([]byte, len(sealMagic)+saltSize)
	copy(head, sealMagic)
	if _, err := rand.Read(head[len(sealMagic):]); err != nil {
		return nil, err
	}
	aead, err := sealer(code, head[len(sealMagic):])
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append(append([]byte{}, head...), nonce...)
	return aead.Seal(out, nonce, plain.Bytes(), head), nil
}

// Open writes to w what Seal sealed. Nothing is written with a wrong code
// or if a single bit changed on the way.
func Open(code string, sealed []byte, w io.Writer) error {
	code, err := ReadCode(code)
	if err != nil {
		return err
	}
	n := len(sealMagic) + saltSize
	if len(sealed) < n+12+16 || string(sealed[:len(sealMagic)]) != sealMagic {
		return ErrDamaged
	}
	head := sealed[:n]
	aead, err := sealer(code, head[len(sealMagic):])
	if err != nil {
		return err
	}
	plain, err := aead.Open(nil, sealed[n:n+12], sealed[n+12:], head)
	if err != nil {
		return ErrWrongCode
	}
	z, err := gzip.NewReader(bytes.NewReader(plain))
	if err != nil {
		return ErrDamaged
	}
	got, err := io.Copy(w, io.LimitReader(z, maxOpened+1))
	if err != nil {
		return fmt.Errorf("the copy could not be opened: %w", err)
	}
	if got > maxOpened {
		return ErrDamaged
	}
	return nil
}
