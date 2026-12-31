/*
Copyright The k3sm Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package clusterid

import (
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	idBytes  = 16 // 128 bits
	idLength = 26 // 25 characters of 5 bits and one of 3

	// idAlphabet is the RFC 4648 base32 alphabet in lower case. The index of a
	// character is its value.
	idAlphabet = "abcdefghijklmnopqrstuvwxyz234567"

	// idUnusedBits masks the low bits of the last character that encode nothing.
	idUnusedBits = 0b11

	// zeroID is the ID of 128 zero bits. It has the form of an ID, but it is what a
	// broken source of randomness yields, and every cluster that mints from such a
	// source would get it. It is therefore not valid.
	zeroID ID = "aaaaaaaaaaaaaaaaaaaaaaaaaa"

	// maxEchoBytes is how much of an invalid input an error repeats.
	maxEchoBytes = 80
)

// ErrInvalidID reports a string that is not a cluster ID. Compare with errors.Is.
var ErrInvalidID = errors.New("invalid cluster id")

var idEncoding = base32.NewEncoding(idAlphabet).WithPadding(base32.NoPadding)

// ID is a cluster ID: 128 random bits as 26 characters of [a-z2-7]. The zero value
// is not a valid ID, and neither is the ID of 128 zero bits.
type ID string

// New mints an ID from crypto/rand. It never returns the ID of 128 zero bits, which
// is the value a broken source of randomness yields: it returns an error instead,
// and does not try such a source again.
func New() (ID, error) {
	return mint(rand.Reader)
}

// mint returns the ID of the next 128 bits of r.
func mint(r io.Reader) (ID, error) {
	var b [idBytes]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return "", fmt.Errorf("mint cluster id: %w", err)
	}
	id := encodeID(b)
	if err := id.Validate(); err != nil {
		return "", fmt.Errorf("mint cluster id: %w", err)
	}
	return id, nil
}

// encodeID returns the one spelling of b.
func encodeID(b [idBytes]byte) ID {
	return ID(idEncoding.EncodeToString(b[:]))
}

// Parse returns s as an ID, or an error that wraps ErrInvalidID if s is not exactly
// the spelling New writes. The ID of 128 zero bits, which New never returns, is
// refused too.
func Parse(s string) (ID, error) {
	id := ID(s)
	if err := id.Validate(); err != nil {
		return "", err
	}
	return id, nil
}

// Validate returns nil if id is a valid ID, and otherwise an error that wraps
// ErrInvalidID.
func (id ID) Validate() error {
	s := string(id)
	if len(s) != idLength {
		return fmt.Errorf("%w %q: %d bytes, want %d", ErrInvalidID, echo(s), len(s), idLength)
	}
	// The characters are checked here and not by the base32 decoder, which skips
	// line breaks and ignores the unused bits.
	for i := range len(s) {
		value := strings.IndexByte(idAlphabet, s[i])
		if value < 0 {
			return fmt.Errorf("%w %q: byte %d is not in [a-z2-7]", ErrInvalidID, echo(s), i)
		}
		if i == idLength-1 && value&idUnusedBits != 0 {
			return fmt.Errorf("%w %q: the unused bits of the last character are not zero", ErrInvalidID, echo(s))
		}
	}
	if id == zeroID {
		return fmt.Errorf("%w %q: all 128 bits are zero", ErrInvalidID, echo(s))
	}
	return nil
}

// String returns id as a string.
func (id ID) String() string {
	return string(id)
}

// echo returns the part of an invalid input that an error may repeat.
func echo(s string) string {
	return s[:min(len(s), maxEchoBytes)]
}
