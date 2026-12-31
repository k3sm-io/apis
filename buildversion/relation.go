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

import "cmp"

// Relation is the answer of Relate. It is not a number to sort by: some pairs of
// versions have no order.
//
// A caller checks the Class of both versions first, and then names the answers it
// accepts, as in r == Same || r == Newer. No other form is safe. NotComparable is
// the zero value, so each of r != Older, r != Newer, r <= Same and r < Newer is
// true for it and lets a pair without an order through.
type Relation uint8

// The relations. The zero value is NotComparable, so an answer nobody assigned
// is never taken for an order.
const (
	// NotComparable says that the two versions have no order.
	NotComparable Relation = iota
	// Older says that the first version comes before the second.
	Older
	// Same says that the two are one version. It does not mean the same tag or
	// the same payload: see Version.
	Same
	// Newer says that the first version comes after the second.
	Newer
)

// String returns "older", "same", "newer" or "not comparable".
func (r Relation) String() string {
	switch r {
	case Older:
		return "older"
	case Same:
		return "same"
	case Newer:
		return "newer"
	default:
		return "not comparable"
	}
}

// Relate says how a stands to b: Older means that a is older than b. Two versions
// have an order only in these cases:
//
//   - Each is a ClassRelease or a ClassCandidate. They are ordered by X.Y.Z, then
//     by N, and a release is newer than every candidate for it.
//   - Both are ClassRoll, both are ClassFull or both are ClassTest. They are
//     ordered by X.Y.Z, then by C. With those equal they are Same when both name
//     the same commit, and NotComparable when the commits differ or when either
//     names none. A version without a commit is therefore not comparable with
//     itself. The commit never makes one version older or newer.
//
// Every other pair is NotComparable. That holds for a roll build against a
// release or a candidate, and for ClassUnknown (the zero Version and a dirty
// build included) and ClassCandidateZero against anything, themselves included.
//
// The order of roll, full and test builds is for display only, because C is
// comparable only between builds of one branch. An answer other than
// NotComparable does not say that either version is a release: whether to accept
// a version is decided from its Class.
//
// A caller acts only on an answer it names: r == Same || r == Newer accepts, and
// r != Older, r != Newer, r <= Same and r < Newer all let NotComparable through.
// A build with a count and no commit is never Same as anything, itself included,
// so a caller must not repeat an action until the answer is Same.
//
// Relate answers for versions that Parse returned. For one that a caller filled
// in, it is NotComparable when the version is dirty, or when a release or a
// candidate has a Candidate, Count or SHA that its form cannot hold. Nothing else
// is validated.
func Relate(a, b Version) Relation {
	// Parse never gives a dirty build a known class. A caller might.
	if a.Dirty || b.Dirty {
		return NotComparable
	}
	core := cmp.Or(
		cmp.Compare(a.Major, b.Major),
		cmp.Compare(a.Minor, b.Minor),
		cmp.Compare(a.Patch, b.Patch),
	)
	switch a.Class {
	case ClassRelease, ClassCandidate:
		if !isCanonical(a) || !isCanonical(b) {
			return NotComparable
		}
		if core == 0 && a.Class != b.Class {
			if a.Class == ClassCandidate {
				return Older
			}
			return Newer
		}
		// N is 0 in a release.
		return relationOf(cmp.Or(core, cmp.Compare(a.Candidate, b.Candidate)))
	case ClassRoll, ClassFull, ClassTest:
		if a.Class != b.Class {
			return NotComparable
		}
		order := cmp.Or(core, cmp.Compare(a.Count, b.Count))
		if order == 0 && (a.SHA == "" || a.SHA != b.SHA) {
			return NotComparable
		}
		return relationOf(order)
	default:
		return NotComparable
	}
}

// isCanonical reports whether v is a release or a cut candidate, with only the
// fields that Parse fills in for one.
func isCanonical(v Version) bool {
	if v.Count != 0 || v.SHA != "" {
		return false
	}
	switch v.Class {
	case ClassRelease:
		return v.Candidate == 0
	case ClassCandidate:
		return v.Candidate != 0
	default:
		return false
	}
}

// relationOf names the result of a cmp.Compare.
func relationOf(order int) Relation {
	switch {
	case order < 0:
		return Older
	case order > 0:
		return Newer
	default:
		return Same
	}
}
