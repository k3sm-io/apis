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
	"fmt"
)

// maxMemberNameLength is the longest DNS-1123 label.
const maxMemberNameLength = 63

// ErrInvalidMemberName reports a string that is not a member name. Compare with
// errors.Is.
var ErrInvalidMemberName = errors.New("invalid member name")

// MemberName is the name a cluster is known by among several clusters. It is a
// DNS-1123 label: 1 to 63 lowercase letters, digits and "-", with a letter or a
// digit at both ends. The zero value is not a valid name.
type MemberName string

// ParseMemberName returns s as a MemberName, or an error that wraps
// ErrInvalidMemberName. It folds no case and trims nothing.
func ParseMemberName(s string) (MemberName, error) {
	n := MemberName(s)
	if err := n.Validate(); err != nil {
		return "", err
	}
	return n, nil
}

// Validate returns nil if n is a valid name, and otherwise an error that wraps
// ErrInvalidMemberName.
func (n MemberName) Validate() error {
	s := string(n)
	if len(s) < 1 || len(s) > maxMemberNameLength {
		return fmt.Errorf("%w %q: %d bytes, want 1 to %d", ErrInvalidMemberName, echo(s), len(s), maxMemberNameLength)
	}
	for i := range len(s) {
		c := s[i]
		if c != '-' && !isLowerAlphanumeric(c) {
			return fmt.Errorf("%w %q: byte %d is not in [a-z0-9-]", ErrInvalidMemberName, echo(s), i)
		}
	}
	if s[0] == '-' || s[len(s)-1] == '-' {
		return fmt.Errorf("%w %q: must start and end with a letter or a digit", ErrInvalidMemberName, echo(s))
	}
	return nil
}

// String returns n as a string.
func (n MemberName) String() string {
	return string(n)
}

func isLowerAlphanumeric(c byte) bool {
	return 'a' <= c && c <= 'z' || '0' <= c && c <= '9'
}
