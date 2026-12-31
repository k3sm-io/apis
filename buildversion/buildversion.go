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

package buildversion

import (
	"errors"
	"fmt"
	"strings"
)

// The limits Parse applies. Anything over one is ClassUnknown with ErrLimit.
const (
	maxBytes           = 128
	maxIdentifiers     = 8 // after X.Y.Z, the tail included
	maxDigits          = 9 // X, Y, Z and C; such a number always fits a uint32
	maxCandidateDigits = 4 // N
	shaDigits          = 12

	// The abbreviated commit of the old development and snapshot forms: git
	// writes 7 digits, and more when 7 are ambiguous.
	minOldSHADigits = 7
	maxOldSHADigits = 40
)

// The reasons Parse gives for ClassUnknown. Compare with errors.Is.
var (
	// ErrLimit reports a string over one of the parser's limits: its length,
	// its identifier count, the digits of a number, or a byte outside ASCII.
	ErrLimit = errors.New("over a build version limit")
	// ErrMalformed reports a string that is no form this package knows.
	ErrMalformed = errors.New("not a build version")
	// ErrDirty reports a build from a modified tree: a version that would have
	// a known class without its ".dirty". It is the one error that comes with
	// a Version whose fields are filled in.
	ErrDirty = errors.New("built from a modified tree")
	// ErrUnstamped reports a build that carries no version: "dev", or the
	// "unknown" prerelease.
	ErrUnstamped = errors.New("build carries no version")
	// ErrPseudoVersion reports a Go pseudo-version.
	ErrPseudoVersion = errors.New("go pseudo-version names no build tier")
	// ErrOldDev reports the one older development form,
	// X.Y.Z-dev.<commit> or X.Y.Z-dev.<commit>.dirty, with an optional leading
	// "v" and numbers under the usual limits. The commit is 7 to 40 lowercase
	// hex digits. Any other "-dev" string is ErrMalformed.
	ErrOldDev = errors.New("old development version names no build tier")
	// ErrSnapshot reports a snapshot build, X.Y.Z-snapshot-<commit>, with the
	// commit written as in ErrOldDev and nothing after it.
	ErrSnapshot = errors.New("snapshot version names no build tier")
)

// Class says which form a version string has. It is what a caller decides from:
// name the classes that are allowed and refuse every other one.
type Class uint8

// The classes. The zero value is ClassUnknown, so a Version nobody parsed is
// never taken for a known build.
const (
	// ClassUnknown is every string that has none of the forms below, and every
	// build from a modified tree.
	ClassUnknown Class = iota
	// ClassRelease is X.Y.Z.
	ClassRelease
	// ClassCandidate is a cut release candidate, X.Y.Z-rc.N with N from 1.
	ClassCandidate
	// ClassCandidateZero is X.Y.Z-rc.0, which is never cut. No gate accepts it.
	ClassCandidateZero
	// ClassRoll is X.Y.Z-rc.0.C, a build of the rc build tier that was never
	// cut. It is not a release.
	ClassRoll
	// ClassFull is X.Y.Z-full.C.
	ClassFull
	// ClassTest is X.Y.Z-test.C.
	ClassTest
)

// String returns the name of the class, as Corpus spells it.
func (c Class) String() string {
	switch c {
	case ClassRelease:
		return "release"
	case ClassCandidate:
		return "candidate"
	case ClassCandidateZero:
		return "candidate-zero"
	case ClassRoll:
		return "roll"
	case ClassFull:
		return "full"
	case ClassTest:
		return "test"
	default:
		return "unknown"
	}
}

// Version is a parsed build version. The zero value is of ClassUnknown. Two
// spellings of one version (a leading "v", a tail joined by ".") parse to equal
// values, so equal values do not mean the same tag. They do not mean the same
// payload either: the commit names one source repository, and a build may take
// code from others. Compare the raw strings or a digest for identity.
//
// A Version of ClassUnknown is the zero value, except for a build from a
// modified tree: that one has Dirty set and keeps its numbers, its commit and
// its Tier, for display only. A caller that sees ClassUnknown never compares
// the version, whatever the other fields hold.
type Version struct {
	// Class is the form of the version.
	Class Class
	// Major, Minor and Patch are X, Y and Z.
	Major, Minor, Patch uint32
	// Candidate is N of a ClassCandidate, and 0 in every other class.
	Candidate uint32
	// Count is C of a ClassRoll, ClassFull or ClassTest, or of a dirty build,
	// and 0 in every other version.
	Count uint32
	// SHA is the 12 lowercase hex digits of the source commit, or empty when
	// the version names none. Only a version with a Count has one.
	SHA string
	// Dirty reports a build from a modified tree. Parse sets it only together
	// with ClassUnknown and ErrDirty.
	Dirty bool

	// tier is the word a dirty build named, and empty in every other version.
	tier string
}

// Tier returns the word of the build tier: "full", "test", "rc" or "release",
// or the empty string for ClassUnknown. A dirty build is the exception: it is
// ClassUnknown and Tier still returns the word its string named, for display and
// for a refusal message. ClassRoll, ClassCandidate and ClassCandidateZero are
// all "rc", so the word alone never says that a build was released. The word is
// for display: a caller decides from Class, never from Tier.
func (v Version) Tier() string {
	switch v.Class {
	case ClassRelease:
		return "release"
	case ClassCandidate, ClassCandidateZero, ClassRoll:
		return "rc"
	case ClassFull:
		return "full"
	case ClassTest:
		return "test"
	default:
		return v.tier
	}
}

// String returns the canonical spelling: no leading "v", and the tail joined by
// "+". For ClassUnknown, a dirty build included, it returns "unknown", which
// Parse does not accept. The spelling is canonical only for a Version that Parse
// returned: the fields of any other are printed unchecked.
func (v Version) String() string {
	core := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	switch v.Class {
	case ClassRelease:
		return core
	case ClassCandidate:
		return fmt.Sprintf("%s-rc.%d", core, v.Candidate)
	case ClassCandidateZero:
		return core + "-rc.0"
	case ClassRoll:
		return fmt.Sprintf("%s-rc.0.%d%s", core, v.Count, v.tail())
	case ClassFull:
		return fmt.Sprintf("%s-full.%d%s", core, v.Count, v.tail())
	case ClassTest:
		return fmt.Sprintf("%s-test.%d%s", core, v.Count, v.tail())
	default:
		return "unknown"
	}
}

// tail returns the canonical commit tail, or the empty string.
func (v Version) tail() string {
	if v.SHA == "" {
		return ""
	}
	return "+" + v.SHA
}

// Parse reads a build version. The error is nil exactly when the class is known,
// and otherwise wraps one of the package's sentinels. A nil error does not mean
// that the build is a release or that a gate may accept it (X.Y.Z-rc.0 has a nil
// error): a caller decides from Class.
//
// With an error the Version is the zero value, with one exception. A build from
// a modified tree gives ErrDirty and a Version of ClassUnknown that has Dirty
// set and keeps the numbers, the commit and the Tier the string named, for
// display and for a refusal message. A caller that sees ClassUnknown never
// compares the version, whatever the other fields hold.
func Parse(s string) (Version, error) {
	// The length goes first, and an over-long string is not echoed.
	if len(s) > maxBytes {
		return Version{}, fmt.Errorf("parse build version of %d bytes: %w", len(s), ErrLimit)
	}
	v, err := parse(s)
	if err != nil {
		return v, fmt.Errorf("parse build version %q: %w", s, err)
	}
	return v, nil
}

// parse reads a string already known to be within maxBytes. With an error other
// than ErrDirty its Version is the zero value.
func parse(s string) (Version, error) {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return Version{}, ErrLimit
		}
	}
	switch s {
	case "dev", "dev+dirty", "dev.dirty":
		return Version{}, ErrUnstamped
	}

	body, meta, hasMeta := strings.Cut(strings.TrimPrefix(s, "v"), "+")
	core, pre, hasPre := strings.Cut(body, "-")
	var ids, metaIDs []string
	if hasPre {
		ids = strings.Split(pre, ".")
	}
	if hasMeta {
		metaIDs = strings.Split(meta, ".")
	}
	if len(ids)+len(metaIDs) > maxIdentifiers {
		return Version{}, ErrLimit
	}

	var v Version
	if err := v.parseCore(core); err != nil {
		return Version{}, err
	}
	if !hasPre {
		// A release takes no tail.
		if hasMeta {
			return Version{}, ErrMalformed
		}
		v.Class = ClassRelease
		return v, nil
	}
	if err := oldForm(ids, hasMeta); err != nil {
		return Version{}, err
	}

	// The first identifier names the build tier. counted is what follows it in
	// a class with a count: C, then the tail when it is joined by ".".
	var counted []string
	switch ids[0] {
	case "full":
		v.Class, counted = ClassFull, ids[1:]
	case "test":
		v.Class, counted = ClassTest, ids[1:]
	case "rc":
		if len(ids) < 2 {
			return Version{}, ErrMalformed
		}
		if ids[1] == "0" && len(ids) > 2 {
			v.Class, counted = ClassRoll, ids[2:]
			break
		}
		n, err := number(ids[1], maxCandidateDigits)
		if err != nil {
			return Version{}, err
		}
		// A candidate takes no tail in either spelling.
		if len(ids) > 2 || hasMeta {
			return Version{}, ErrMalformed
		}
		v.Class, v.Candidate = ClassCandidate, n
		if n == 0 {
			v.Class = ClassCandidateZero
		}
		return v, nil
	default:
		return Version{}, ErrMalformed
	}

	if len(counted) == 0 {
		return Version{}, ErrMalformed
	}
	count, err := number(counted[0], maxDigits)
	if err != nil {
		return Version{}, err
	}
	v.Count = count
	tail := counted[1:]
	if hasMeta {
		// One tail, in one spelling.
		if len(tail) > 0 {
			return Version{}, ErrMalformed
		}
		tail = metaIDs
	}
	if err := v.parseTail(tail); err != nil {
		return Version{}, err
	}
	if v.Dirty {
		// Keep the word before the class that gives it goes.
		v.tier = v.Tier()
		v.Class = ClassUnknown
		return v, ErrDirty
	}
	return v, nil
}

// parseCore reads X.Y.Z.
func (v *Version) parseCore(s string) error {
	fields := strings.Split(s, ".")
	if len(fields) != 3 {
		return ErrMalformed
	}
	for i, dst := range []*uint32{&v.Major, &v.Minor, &v.Patch} {
		n, err := number(fields[i], maxDigits)
		if err != nil {
			return err
		}
		*dst = n
	}
	return nil
}

// parseTail reads the identifiers after C: none, a commit, or a commit and
// "dirty".
func (v *Version) parseTail(ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 2 || len(ids[0]) != shaDigits || !isHex(ids[0]) {
		return ErrMalformed
	}
	if len(ids) == 2 {
		if ids[1] != "dirty" {
			return ErrMalformed
		}
		v.Dirty = true
	}
	v.SHA = ids[0]
	return nil
}

// oldForm names the older form that a prerelease has, or returns nil. No string
// it names has a form Parse accepts, so it only chooses the reason. hasMeta says
// that a "+" follows the prerelease, which the development and snapshot forms
// never had.
func oldForm(ids []string, hasMeta bool) error {
	if ids[0] == "unknown" {
		return ErrUnstamped
	}
	if ids[0] == "dev" {
		exact := len(ids) == 2 || (len(ids) == 3 && ids[2] == "dirty")
		if exact && !hasMeta && isOldSHA(ids[1]) {
			return ErrOldDev
		}
		return ErrMalformed
	}
	if sha, ok := strings.CutPrefix(ids[0], "snapshot-"); ok {
		if len(ids) == 1 && !hasMeta && isOldSHA(sha) {
			return ErrSnapshot
		}
		return ErrMalformed
	}
	for _, id := range ids {
		stamp, rev, ok := strings.Cut(id, "-")
		if ok && len(stamp) == 14 && isDecimal(stamp) && len(rev) == shaDigits && isHex(rev) {
			return ErrPseudoVersion
		}
	}
	return nil
}

// isOldSHA reports whether s is a commit as the old development and snapshot
// forms wrote it.
func isOldSHA(s string) bool {
	return len(s) >= minOldSHADigits && len(s) <= maxOldSHADigits && isHex(s)
}

// number reads a decimal number of at most limit digits, with no leading zero
// except "0" itself. limit is at most maxDigits, so the value cannot overflow.
func number(s string, limit int) (uint32, error) {
	if !isDecimal(s) {
		return 0, ErrMalformed
	}
	if len(s) > limit {
		return 0, ErrLimit
	}
	if len(s) > 1 && s[0] == '0' {
		return 0, ErrMalformed
	}
	var n uint32
	for i := range len(s) {
		n = n*10 + uint32(s[i]-'0')
	}
	return n, nil
}

// isDecimal reports whether s is one or more ASCII digits.
func isDecimal(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// isHex reports whether s is one or more lowercase hex digits.
func isHex(s string) bool {
	for i := range len(s) {
		if (s[i] < '0' || s[i] > '9') && (s[i] < 'a' || s[i] > 'f') {
			return false
		}
	}
	return s != ""
}
