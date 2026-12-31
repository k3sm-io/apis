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

func TestParseMemberName(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		valid bool
	}{
		{"one letter", "a", true},
		{"one digit", "7", true},
		{"letters, digits and hyphens", "east-1", true},
		{"digit first", "1-east", true},
		{"only digits", "123", true},
		{"consecutive hyphens", "a--b", true},
		{"63 characters", strings.Repeat("a", 63), true},

		{"empty", "", false},
		{"64 characters", strings.Repeat("a", 64), false},
		{"upper case", "East", false},
		{"only a hyphen", "-", false},
		{"leading hyphen", "-east", false},
		{"trailing hyphen", "east-", false},
		{"dot", "east.example", false},
		{"underscore", "east_1", false},
		{"slash", "east/1", false},
		{"leading space", " east", false},
		{"trailing space", "east ", false},
		{"trailing line break", "east\n", false},
		{"NUL", "ea\x00st", false},
		{"non-ASCII letter", "\u00e9st", false},
		{"invalid UTF-8", "e\xffst", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseMemberName(tc.in)
			validateErr := MemberName(tc.in).Validate()
			if tc.valid {
				if err != nil || got.String() != tc.in {
					t.Errorf("ParseMemberName(%q) = %q, %v", tc.in, got, err)
				}
				if validateErr != nil {
					t.Errorf("Validate(%q): %v", tc.in, validateErr)
				}
				return
			}
			if !errors.Is(err, ErrInvalidMemberName) || got != "" {
				t.Errorf("ParseMemberName(%q) = %q, %v, want ErrInvalidMemberName", tc.in, got, err)
			}
			if !errors.Is(validateErr, ErrInvalidMemberName) {
				t.Errorf("Validate(%q) = %v, want ErrInvalidMemberName", tc.in, validateErr)
			}
		})
	}
}
