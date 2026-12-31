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
	"errors"
	"testing"
)

// FuzzParse checks that Parse never panics, that it refuses with ErrInvalidID and
// no ID, and that what it accepts round-trips and is a label value.
func FuzzParse(f *testing.F) {
	f.Add(sequentialID)
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		id, err := Parse(s)
		if err != nil {
			if !errors.Is(err, ErrInvalidID) || id != "" {
				t.Fatalf("Parse(%q) = %q, %v", s, id, err)
			}
			return
		}
		if id.String() != s {
			t.Fatalf("Parse(%q) changed its input to %q", s, id)
		}
		if again, err := Parse(id.String()); err != nil || again != id {
			t.Fatalf("Parse(%q) a second time = %q, %v", s, again, err)
		}
		// The bytes an accepted ID stands for have no other spelling.
		var b [idBytes]byte
		if n, err := idEncoding.Decode(b[:], []byte(s)); err != nil || n != idBytes {
			t.Fatalf("decode %q: %d bytes, %v", s, n, err)
		}
		if got := encodeID(b); got != id {
			t.Fatalf("%q has a second spelling %q", id, got)
		}
		if !isLabelValue(s) {
			t.Fatalf("ID %q is not a label value", s)
		}
	})
}
