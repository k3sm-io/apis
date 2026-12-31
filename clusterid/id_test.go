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
	"strings"
	"testing"
)

// testID is a valid ID, of the UUID version the API server generates.
const testID = "f47ac10b-58cc-4372-a567-0e02b2c3d479"

// validIDs has UUIDs of several versions and variants.
var validIDs = []struct {
	name string
	in   string
}{
	{"version 1", "6ba7b810-9dad-11d1-80b4-00c04fd430c8"},
	{"version 3", "6fa459ea-ee8a-3ca4-894e-db77e160355e"},
	{"version 4", testID},
	{"version 5", "886313e1-3b8a-5372-9b90-0c9aee199e5d"},
	{"version 7", "017f22e2-79b0-7cc3-98c4-dc0c0c07398f"},
	{"no version, another variant", "00000000-0000-0000-c000-000000000046"},
	{"only the last bit set", "00000000-0000-0000-0000-000000000001"},
	{"all bits set", "ffffffff-ffff-ffff-ffff-ffffffffffff"},
}

func TestClusterIDRoundTripAndValidation(t *testing.T) {
	for _, tc := range validIDs {
		t.Run("accepts "+tc.name, func(t *testing.T) {
			id, err := Parse(tc.in)
			if err != nil || id.String() != tc.in {
				t.Fatalf("Parse(%q) = %q, %v", tc.in, id, err)
			}
			if again, err := Parse(id.String()); err != nil || again != id {
				t.Errorf("Parse(%q) a second time = %q, %v", id, again, err)
			}
			if err := id.Validate(); err != nil {
				t.Errorf("Validate(%q): %v", id, err)
			}
			if got, err := FromNamespaceUID(tc.in); err != nil || got != id {
				t.Errorf("FromNamespaceUID(%q) = %q, %v, want %q", tc.in, got, err, id)
			}
		})
	}

	invalid := []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"35 characters", testID[:35]},
		{"37 characters", testID + "0"},
		{"all upper case", strings.ToUpper(testID)},
		{"one upper case letter", "F" + testID[1:]},
		{"no hyphens", strings.ReplaceAll(testID, "-", "")},
		{"digit for the first hyphen", "f47ac10b058cc-4372-a567-0e02b2c3d479"},
		{"digit for the last hyphen", "f47ac10b-58cc-4372-a56700e02b2c3d479"},
		{"first hyphen one early", "f47ac10-b58cc-4372-a567-0e02b2c3d479"},
		{"last hyphen one late", "f47ac10b-58cc-4372-a5670-e02b2c3d479"},
		{"hyphen for the last digit", testID[:35] + "-"},
		{"underscores for hyphens", strings.ReplaceAll(testID, "-", "_")},
		{"letter g", "g" + testID[1:]},
		{"letter g at the end", testID[:35] + "g"},
		{"NUL", "\x00" + testID[1:]},
		{"two-byte letter, 36 bytes", "\u00e9" + testID[2:]},
		{"invalid UTF-8", "\xff" + testID[1:]},
		{"braces", "{" + testID + "}"},
		{"braces inside the length", "{" + testID[1:35] + "}"},
		{"urn prefix", "urn:uuid:" + testID},
		{"urn prefix inside the length", "urn:uuid:" + testID[9:]},
		{"leading space", " " + testID},
		{"trailing space", testID + " "},
		{"trailing line break", testID + "\n"},
		{"leading space inside the length", " " + testID[1:]},
		{"trailing space inside the length", testID[:35] + " "},
		{"nil UUID", "00000000-0000-0000-0000-000000000000"},
		{"26 characters of base32", "aaaqeayeaudaocajbifqydiob4"},
	}
	for _, tc := range invalid {
		t.Run("refuses "+tc.name, func(t *testing.T) {
			got, err := Parse(tc.in)
			if !errors.Is(err, ErrInvalidID) || got != "" {
				t.Errorf("Parse(%q) = %q, %v, want ErrInvalidID", tc.in, got, err)
			}
			got, err = FromNamespaceUID(tc.in)
			if !errors.Is(err, ErrInvalidID) || got != "" {
				t.Errorf("FromNamespaceUID(%q) = %q, %v, want ErrInvalidID", tc.in, got, err)
			}
			if err := ID(tc.in).Validate(); !errors.Is(err, ErrInvalidID) {
				t.Errorf("Validate(%q) = %v, want ErrInvalidID", tc.in, err)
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
