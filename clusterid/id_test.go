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
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

// sequentialID is the ID of the bytes 0 to 15.
const sequentialID = "aaaqeayeaudaocajbifqydiob4"

func TestClusterIDRoundTripAndValidation(t *testing.T) {
	t.Run("minted IDs round-trip", func(t *testing.T) {
		const mints = 2000
		seen := make(map[ID]bool, mints)
		for range mints {
			id, err := New()
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			if len(id) != 26 || strings.Trim(string(id), "abcdefghijklmnopqrstuvwxyz234567") != "" {
				t.Fatalf("New minted %q, want 26 characters of [a-z2-7]", id)
			}
			got, err := Parse(id.String())
			if err != nil || got != id {
				t.Fatalf("Parse(%q) = %q, %v", id, got, err)
			}
			if err := id.Validate(); err != nil {
				t.Fatalf("Validate(%q): %v", id, err)
			}
			if seen[id] {
				t.Fatalf("New minted %q twice", id)
			}
			seen[id] = true
		}
	})

	head := sequentialID[:25]
	invalid := []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"25 characters", head},
		{"27 characters", sequentialID + "a"},
		{"all upper case", strings.ToUpper(sequentialID)},
		{"one upper case letter", "A" + sequentialID[1:]},
		{"padded to a base32 block", sequentialID + "======"},
		{"padding inside the length", head + "="},
		{"digit 0", "0" + sequentialID[1:]},
		{"digit 1", "1" + sequentialID[1:]},
		{"digit 8", "8" + sequentialID[1:]},
		{"digit 9", "9" + sequentialID[1:]},
		{"hyphen", "a-" + sequentialID[2:]},
		{"NUL", "a\x00" + sequentialID[2:]},
		{"line break inside the length", "a\n" + sequentialID[2:]},
		{"line break beyond the length", "a\n" + sequentialID[1:]},
		{"two-byte letter, 26 bytes", "\u00e9" + sequentialID[2:]},
		{"invalid UTF-8", "\xff" + sequentialID[1:]},
		{"non-canonical last character", head + "5"},
		{"all bits zero", strings.Repeat("a", 26)},
		{"leading space", " " + sequentialID},
		{"trailing space", sequentialID + " "},
		{"trailing line break", sequentialID + "\n"},
		{"leading space inside the length", " " + sequentialID[1:]},
		{"trailing space inside the length", head + " "},
	}
	for _, tc := range invalid {
		t.Run("refuses "+tc.name, func(t *testing.T) {
			got, err := Parse(tc.in)
			if !errors.Is(err, ErrInvalidID) || got != "" {
				t.Errorf("Parse(%q) = %q, %v, want ErrInvalidID", tc.in, got, err)
			}
			if err := ID(tc.in).Validate(); !errors.Is(err, ErrInvalidID) {
				t.Errorf("Validate(%q) = %v, want ErrInvalidID", tc.in, err)
			}
		})
	}
}

// TestIDLastCharacter tries the whole alphabet as the last character. Its low two
// bits encode nothing, so one character in four is canonical.
func TestIDLastCharacter(t *testing.T) {
	const canonical = "aeimquy4"
	for _, c := range "abcdefghijklmnopqrstuvwxyz234567" {
		s := sequentialID[:25] + string(c)
		_, err := Parse(s)
		if strings.ContainsRune(canonical, c) {
			if err != nil {
				t.Errorf("Parse(%q): %v", s, err)
			}
		} else if !errors.Is(err, ErrInvalidID) {
			t.Errorf("Parse(%q) = %v, want ErrInvalidID", s, err)
		}
	}
}

func TestEncodeID(t *testing.T) {
	var sequential, ones [16]byte
	for i := range 16 {
		sequential[i] = byte(i)
		ones[i] = 0xff
	}
	tests := []struct {
		name string
		in   [16]byte
		want ID
	}{
		{"zeros", [16]byte{}, ID(strings.Repeat("a", 26))},
		{"ones", ones, ID(strings.Repeat("7", 25) + "4")},
		{"sequential", sequential, sequentialID},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := encodeID(tc.in)
			if got != tc.want {
				t.Errorf("encodeID = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMint(t *testing.T) {
	tests := []struct {
		name    string
		in      []byte
		want    ID
		wantErr error
	}{
		{"sequential bytes", []byte("\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f"), sequentialID, nil},
		{"only the last bit set", append(make([]byte, 15), 1), ID(strings.Repeat("a", 25) + "e"), nil},
		{"all bits zero", make([]byte, 16), "", ErrInvalidID},
		{"a source that ends early", make([]byte, 15), "", io.ErrUnexpectedEOF},
		{"an empty source", nil, "", io.EOF},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := mint(bytes.NewReader(tc.in))
			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("mint = %q, %v, want %q, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

// TestErrorsEchoAtMost80Bytes covers both types, which share the limit.
func TestErrorsEchoAtMost80Bytes(t *testing.T) {
	_, idErr := Parse(strings.Repeat("Z", 5000))
	_, nameErr := ParseMemberName(strings.Repeat("Z", 5000))
	for name, err := range map[string]error{"ID": idErr, "MemberName": nameErr} {
		if err == nil {
			t.Errorf("%s: 5000 bytes accepted", name)
			continue
		}
		if got := strings.Count(err.Error(), "Z"); got != 80 {
			t.Errorf("%s: the error repeats %d bytes of the input, want 80", name, got)
		}
	}

	// A control character must reach a log only in its quoted form.
	_, idErr = Parse("a\nb")
	if idErr == nil || !strings.Contains(idErr.Error(), `"a\nb"`) {
		t.Errorf("Parse error %v does not quote its input", idErr)
	}
}
