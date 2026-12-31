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
	"regexp"
	"testing"
)

// canonicalUUID states the form of an ID a second time, independently of Validate.
var canonicalUUID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// FuzzParse checks that Parse never panics, that it accepts exactly the canonical
// UUIDs other than the nil UUID, that it refuses with ErrInvalidID and no ID, and
// that what it accepts round-trips unchanged and is a label value.
func FuzzParse(f *testing.F) {
	for _, tc := range validIDs {
		f.Add(tc.in)
	}
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		want := canonicalUUID.MatchString(s) && s != "00000000-0000-0000-0000-000000000000"
		id, err := Parse(s)
		if (err == nil) != want {
			t.Fatalf("Parse(%q) = %q, %v, want accepted: %t", s, id, err, want)
		}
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
		if !isLabelValue(s) {
			t.Fatalf("ID %q is not a label value", s)
		}
	})
}
