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

const (
	// idLength is 32 hexadecimal digits and 4 hyphens.
	idLength = 36

	// nilID is the nil UUID. It has the form of an ID, but it identifies nothing.
	nilID ID = "00000000-0000-0000-0000-000000000000"

	// maxEchoBytes is how much of an invalid input an error repeats.
	maxEchoBytes = 80
)

// ErrInvalidID reports a string that is not a cluster ID. Compare with errors.Is.
var ErrInvalidID = errors.New("invalid cluster id")

// ID is a cluster ID: the UID of the cluster's kube-system namespace, a UUID in
// canonical lowercase form. The zero value is not a valid ID, and neither is the nil
// UUID.
type ID string

// FromNamespaceUID returns the ID of the cluster whose kube-system namespace has the
// UID uid, or an error that wraps ErrInvalidID. That UID is the only source of an ID.
// The caller passes the UID of the kube-system namespace and of no other object, and
// must never write the result back to the cluster or replace it. The function accepts
// exactly what Parse accepts. It cannot tell which object a UID belongs to.
func FromNamespaceUID(uid string) (ID, error) {
	return Parse(uid)
}

// Parse returns s as an ID, or an error that wraps ErrInvalidID if s is not a UUID in
// canonical form or is the nil UUID. It folds no case and trims nothing.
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
	for i := range len(s) {
		switch i {
		case 8, 13, 18, 23:
			if s[i] != '-' {
				return fmt.Errorf("%w %q: byte %d is not a hyphen", ErrInvalidID, echo(s), i)
			}
		default:
			if !isLowerHex(s[i]) {
				return fmt.Errorf("%w %q: byte %d is not in [0-9a-f]", ErrInvalidID, echo(s), i)
			}
		}
	}
	if id == nilID {
		return fmt.Errorf("%w %q: the nil UUID", ErrInvalidID, echo(s))
	}
	return nil
}

// String returns id as a string.
func (id ID) String() string {
	return string(id)
}

func isLowerHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f'
}

// echo returns the part of an invalid input that an error may repeat.
func echo(s string) string {
	return s[:min(len(s), maxEchoBytes)]
}
