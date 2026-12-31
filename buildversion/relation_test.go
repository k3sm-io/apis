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

import "testing"

// matrixClasses are the rows and columns of the comparability matrix.
var matrixClasses = []string{"canonical", "roll", "full", "test", "unknown"}

// matrixClass returns the row of the comparability matrix that v belongs to.
func matrixClass(v Version) string {
	switch v.Class {
	case ClassRelease, ClassCandidate:
		return "canonical"
	case ClassRoll:
		return "roll"
	case ClassFull:
		return "full"
	case ClassTest:
		return "test"
	default:
		// Candidate zero is never cut, so it has no order either.
		return "unknown"
	}
}

// inverse returns the relation of b to a, given that of a to b.
func inverse(r Relation) Relation {
	switch r {
	case Older:
		return Newer
	case Newer:
		return Older
	default:
		return r
	}
}

// parsed returns the Version that Parse gives for s, without the reason when it
// is unknown.
func parsed(s string) Version {
	v, _ := Parse(s) // the class says all these tests need
	return v
}

func TestRelationMatrix(t *testing.T) {
	tests := []struct {
		classA, classB string // the cell
		a, b           string
		want           Relation
	}{
		// Across classes. The first version has the higher numbers, so a comparer
		// that forgot the class would call it newer.
		{"canonical", "roll", "0.3.3", "0.3.2-rc.0.57+2eda966a1b2c", NotComparable},
		{"canonical", "full", "0.3.3", "0.3.2-full.57+2eda966a1b2c", NotComparable},
		{"canonical", "test", "0.3.3", "0.3.2-test.57+2eda966a1b2c", NotComparable},
		{"canonical", "unknown", "0.3.3", "0.3.2-test.57+2eda966a1b2c.dirty", NotComparable},
		{"roll", "canonical", "0.3.3-rc.0.57+2eda966a1b2c", "0.3.2", NotComparable},
		{"roll", "full", "0.3.3-rc.0.57+2eda966a1b2c", "0.3.2-full.57+2eda966a1b2c", NotComparable},
		{"roll", "test", "0.3.3-rc.0.57+2eda966a1b2c", "0.3.2-test.57+2eda966a1b2c", NotComparable},
		{"roll", "unknown", "0.3.3-rc.0.57+2eda966a1b2c", "0.3.2-test.57+2eda966a1b2c.dirty", NotComparable},
		{"full", "canonical", "0.3.3-full.57+2eda966a1b2c", "0.3.2", NotComparable},
		{"full", "roll", "0.3.3-full.57+2eda966a1b2c", "0.3.2-rc.0.57+2eda966a1b2c", NotComparable},
		{"full", "test", "0.3.3-full.57+2eda966a1b2c", "0.3.2-test.57+2eda966a1b2c", NotComparable},
		{"full", "unknown", "0.3.3-full.57+2eda966a1b2c", "0.3.2-test.57+2eda966a1b2c.dirty", NotComparable},
		{"test", "canonical", "0.3.3-test.57+2eda966a1b2c", "0.3.2", NotComparable},
		{"test", "roll", "0.3.3-test.57+2eda966a1b2c", "0.3.2-rc.0.57+2eda966a1b2c", NotComparable},
		{"test", "full", "0.3.3-test.57+2eda966a1b2c", "0.3.2-full.57+2eda966a1b2c", NotComparable},
		{"test", "unknown", "0.3.3-test.57+2eda966a1b2c", "0.3.2-test.57+2eda966a1b2c.dirty", NotComparable},
		{"unknown", "canonical", "0.3.3-rc.0.57+2eda966a1b2c.dirty", "0.3.2", NotComparable},
		{"unknown", "roll", "0.3.3-rc.0.57+2eda966a1b2c.dirty", "0.3.2-rc.0.57+2eda966a1b2c", NotComparable},
		{"unknown", "full", "0.3.3-rc.0.57+2eda966a1b2c.dirty", "0.3.2-full.57+2eda966a1b2c", NotComparable},
		{"unknown", "test", "0.3.3-rc.0.57+2eda966a1b2c.dirty", "0.3.2-test.57+2eda966a1b2c", NotComparable},

		// A roll build is not older than the candidate or the release it precedes.
		{"roll", "canonical", "0.3.2-rc.0.57+2eda966a1b2c", "0.3.2-rc.1", NotComparable},
		{"roll", "canonical", "0.3.2-rc.0.57+2eda966a1b2c", "0.3.2", NotComparable},

		// Canonical: X.Y.Z, then N, then the release.
		{"canonical", "canonical", "0.3.2", "v0.3.2", Same},
		{"canonical", "canonical", "0.3.2-rc.1", "v0.3.2-rc.1", Same},
		{"canonical", "canonical", "1.0.0", "2.0.0", Older},
		{"canonical", "canonical", "9.0.0", "10.0.0", Older},
		{"canonical", "canonical", "1.9.9", "2.0.0", Older},
		{"canonical", "canonical", "0.3.0", "0.4.0", Older},
		{"canonical", "canonical", "0.9.0", "0.10.0", Older},
		{"canonical", "canonical", "0.3.9", "0.4.0", Older},
		{"canonical", "canonical", "0.3.1", "0.3.2", Older},
		{"canonical", "canonical", "0.3.9", "0.3.10", Older},
		{"canonical", "canonical", "0.3.2-rc.1", "0.3.2-rc.2", Older},
		{"canonical", "canonical", "0.3.2-rc.9", "0.3.2-rc.10", Older},
		{"canonical", "canonical", "0.3.2-rc.1", "0.3.2", Older},
		{"canonical", "canonical", "0.3.2-rc.9999", "0.3.2", Older},
		{"canonical", "canonical", "0.3.1", "0.3.2-rc.1", Older},
		{"canonical", "canonical", "0.3.2-rc.9", "0.3.3-rc.1", Older},

		// Two roll builds: X.Y.Z, then C. The commit gives no order.
		{"roll", "roll", "0.3.2-rc.0.57+2eda966a1b2c", "0.3.2-rc.0.57.2eda966a1b2c", Same},
		{"roll", "roll", "9.0.0-rc.0.57+2eda966a1b2c", "10.0.0-rc.0.57+2eda966a1b2c", Older},
		{"roll", "roll", "0.9.0-rc.0.57+2eda966a1b2c", "0.10.0-rc.0.57+2eda966a1b2c", Older},
		{"roll", "roll", "0.3.9-rc.0.57+2eda966a1b2c", "0.3.10-rc.0.57+2eda966a1b2c", Older},
		{"roll", "roll", "0.3.2-rc.0.58+2eda966a1b2c", "0.3.3-rc.0.57+2eda966a1b2c", Older},
		{"roll", "roll", "0.3.2-rc.0.57+2eda966a1b2c", "0.3.2-rc.0.58+2eda966a1b2c", Older},
		{"roll", "roll", "0.3.2-rc.0.9+2eda966a1b2c", "0.3.2-rc.0.10+2eda966a1b2c", Older},
		{"roll", "roll", "0.3.2-rc.0.57+2eda966a1b2c", "0.3.2-rc.0.58+0eda966a1b2c", Older},
		{"roll", "roll", "0.3.2-rc.0.57", "0.3.2-rc.0.58", Older},
		{"roll", "roll", "0.3.2-rc.0.57+2eda966a1b2c", "0.3.2-rc.0.57+0eda966a1b2c", NotComparable},
		{"roll", "roll", "0.3.2-rc.0.57+2eda966a1b2c", "0.3.2-rc.0.57", NotComparable},
		{"roll", "roll", "0.3.2-rc.0.57", "0.3.2-rc.0.57", NotComparable},

		// Two full builds: X.Y.Z, then C. The commit gives no order.
		{"full", "full", "0.3.2-full.57+2eda966a1b2c", "0.3.2-full.57.2eda966a1b2c", Same},
		{"full", "full", "9.0.0-full.57+2eda966a1b2c", "10.0.0-full.57+2eda966a1b2c", Older},
		{"full", "full", "0.9.0-full.57+2eda966a1b2c", "0.10.0-full.57+2eda966a1b2c", Older},
		{"full", "full", "0.3.9-full.57+2eda966a1b2c", "0.3.10-full.57+2eda966a1b2c", Older},
		{"full", "full", "0.3.2-full.58+2eda966a1b2c", "0.3.3-full.57+2eda966a1b2c", Older},
		{"full", "full", "0.3.2-full.57+2eda966a1b2c", "0.3.2-full.58+2eda966a1b2c", Older},
		{"full", "full", "0.3.2-full.9+2eda966a1b2c", "0.3.2-full.10+2eda966a1b2c", Older},
		{"full", "full", "0.3.2-full.57+2eda966a1b2c", "0.3.2-full.58+0eda966a1b2c", Older},
		{"full", "full", "0.3.2-full.57", "0.3.2-full.58", Older},
		{"full", "full", "0.3.2-full.57+2eda966a1b2c", "0.3.2-full.57+0eda966a1b2c", NotComparable},
		{"full", "full", "0.3.2-full.57+2eda966a1b2c", "0.3.2-full.57", NotComparable},
		{"full", "full", "0.3.2-full.57", "0.3.2-full.57", NotComparable},

		// Two test builds: X.Y.Z, then C. The commit gives no order.
		{"test", "test", "0.3.2-test.57+2eda966a1b2c", "0.3.2-test.57.2eda966a1b2c", Same},
		{"test", "test", "9.0.0-test.57+2eda966a1b2c", "10.0.0-test.57+2eda966a1b2c", Older},
		{"test", "test", "0.9.0-test.57+2eda966a1b2c", "0.10.0-test.57+2eda966a1b2c", Older},
		{"test", "test", "0.3.9-test.57+2eda966a1b2c", "0.3.10-test.57+2eda966a1b2c", Older},
		{"test", "test", "0.3.2-test.58+2eda966a1b2c", "0.3.3-test.57+2eda966a1b2c", Older},
		{"test", "test", "0.3.2-test.57+2eda966a1b2c", "0.3.2-test.58+2eda966a1b2c", Older},
		{"test", "test", "0.3.2-test.9+2eda966a1b2c", "0.3.2-test.10+2eda966a1b2c", Older},
		{"test", "test", "0.3.2-test.57+2eda966a1b2c", "0.3.2-test.58+0eda966a1b2c", Older},
		{"test", "test", "0.3.2-test.57", "0.3.2-test.58", Older},
		{"test", "test", "0.3.2-test.57+2eda966a1b2c", "0.3.2-test.57+0eda966a1b2c", NotComparable},
		{"test", "test", "0.3.2-test.57+2eda966a1b2c", "0.3.2-test.57", NotComparable},
		{"test", "test", "0.3.2-test.57", "0.3.2-test.57", NotComparable},

		// Unknown is not comparable even with itself: a dirty build, candidate zero,
		// an older form and a string that is no version.
		{"unknown", "unknown", "0.3.2-rc.0.57+2eda966a1b2c.dirty", "0.3.2-rc.0.57+2eda966a1b2c.dirty", NotComparable},
		{"unknown", "unknown", "0.3.2-full.57+2eda966a1b2c.dirty", "0.3.2-full.57+2eda966a1b2c.dirty", NotComparable},
		{"unknown", "unknown", "0.3.2-test.57+2eda966a1b2c.dirty", "0.3.2-test.57+2eda966a1b2c.dirty", NotComparable},
		{"unknown", "unknown", "0.3.2-rc.0", "0.3.2-rc.0", NotComparable},
		{"unknown", "unknown", "0.1.0-dev.2eda966a1b2c", "0.1.0-dev.2eda966a1b2c", NotComparable},
		{"unknown", "unknown", "dev", "dev", NotComparable},
		{"unknown", "unknown", "", "", NotComparable},

		// Against its clean twin, and candidate zero against its neighbours.
		{"unknown", "roll", "0.3.2-rc.0.57+2eda966a1b2c.dirty", "0.3.2-rc.0.57+2eda966a1b2c", NotComparable},
		{"unknown", "full", "0.3.2-full.57+2eda966a1b2c.dirty", "0.3.2-full.57+2eda966a1b2c", NotComparable},
		{"unknown", "test", "0.3.2-test.57+2eda966a1b2c.dirty", "0.3.2-test.57+2eda966a1b2c", NotComparable},
		{"unknown", "canonical", "0.3.2-rc.0", "0.3.2-rc.1", NotComparable},
		{"unknown", "canonical", "0.3.2-rc.0", "0.3.2", NotComparable},
		{"unknown", "roll", "0.3.2-rc.0", "0.3.2-rc.0.57+2eda966a1b2c", NotComparable},
	}
	seen := map[[2]string]bool{}
	for _, tt := range tests {
		seen[[2]string{tt.classA, tt.classB}] = true
		t.Run(tt.a+" and "+tt.b, func(t *testing.T) {
			a, b := parsed(tt.a), parsed(tt.b)
			if gotA, gotB := matrixClass(a), matrixClass(b); gotA != tt.classA || gotB != tt.classB {
				t.Fatalf("the row is in cell %s, %s, want %s, %s", gotA, gotB, tt.classA, tt.classB)
			}
			if got := Relate(a, b); got != tt.want {
				t.Errorf("Relate(%q, %q) = %s, want %s", tt.a, tt.b, got, tt.want)
			}
			if got, want := Relate(b, a), inverse(tt.want); got != want {
				t.Errorf("Relate(%q, %q) = %s, want %s", tt.b, tt.a, got, want)
			}
		})
	}
	for _, a := range matrixClasses {
		for _, b := range matrixClasses {
			if !seen[[2]string{a, b}] {
				t.Errorf("no row for the cell %s, %s", a, b)
			}
		}
	}
}

func TestRelationZeroValue(t *testing.T) {
	var zero Relation
	if zero != NotComparable {
		t.Errorf("the zero Relation is %s, want %s", zero, NotComparable)
	}
	release := parsed("0.3.2")
	// A caller filled these in. Parse returns only the zero Version among them, and
	// a candidate zero without a number.
	dirty := parsed("0.3.2-full.57+2eda966a1b2c")
	dirty.Dirty = true
	tests := []struct {
		name string
		v    Version
	}{
		{"zero Version", Version{}},
		{"numbers without a class", Version{Minor: 3, Patch: 2}},
		{"dirty build with a known class", dirty},
		{"class out of range", Version{Class: ClassTest + 1, Minor: 3, Patch: 2}},
		{"candidate without a number", Version{Class: ClassCandidate, Minor: 3, Patch: 2}},
		{"candidate with a count", Version{Class: ClassCandidate, Minor: 3, Patch: 2, Candidate: 1, Count: 57}},
		{"candidate with a commit", Version{Class: ClassCandidate, Minor: 3, Patch: 2, Candidate: 1, SHA: "2eda966a1b2c"}},
		{"release with a candidate number", Version{Class: ClassRelease, Minor: 3, Patch: 2, Candidate: 1}},
		{"release with a count", Version{Class: ClassRelease, Minor: 3, Patch: 2, Count: 57}},
		{"release with a commit", Version{Class: ClassRelease, Minor: 3, Patch: 2, SHA: "2eda966a1b2c"}},
		{"candidate zero", Version{Class: ClassCandidateZero, Minor: 3, Patch: 2}},
		{"candidate zero with a number", Version{Class: ClassCandidateZero, Minor: 3, Patch: 2, Candidate: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Relate(tt.v, tt.v); got != NotComparable {
				t.Errorf("Relate with itself = %s, want %s", got, NotComparable)
			}
			if got := Relate(tt.v, release); got != NotComparable {
				t.Errorf("Relate with a release = %s, want %s", got, NotComparable)
			}
			if got := Relate(release, tt.v); got != NotComparable {
				t.Errorf("Relate of a release with it = %s, want %s", got, NotComparable)
			}
		})
	}
}

// TestRelationDirtyTwin sets Dirty on one side only, on a version that is
// otherwise Same as the other side, so the dirty check has to look at each side.
func TestRelationDirtyTwin(t *testing.T) {
	tests := []string{
		"0.3.2",
		"0.3.2-rc.1",
		"0.3.2-rc.0.57+2eda966a1b2c",
		"0.3.2-full.57+2eda966a1b2c",
		"0.3.2-test.57+2eda966a1b2c",
	}
	for _, in := range tests {
		t.Run(in, func(t *testing.T) {
			clean := parsed(in)
			if got := Relate(clean, clean); got != Same {
				t.Fatalf("Relate of the clean build with itself = %s, want %s", got, Same)
			}
			dirty := clean
			dirty.Dirty = true
			if got := Relate(clean, dirty); got != NotComparable {
				t.Errorf("Relate(clean, dirty) = %s, want %s", got, NotComparable)
			}
			if got := Relate(dirty, clean); got != NotComparable {
				t.Errorf("Relate(dirty, clean) = %s, want %s", got, NotComparable)
			}
		})
	}
}

func TestRelationString(t *testing.T) {
	tests := []struct {
		r    Relation
		want string
	}{
		{NotComparable, "not comparable"},
		{Older, "older"},
		{Same, "same"},
		{Newer, "newer"},
		{Newer + 1, "not comparable"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.r.String(); got != tt.want {
				t.Errorf("Relation(%d).String() = %q, want %q", uint8(tt.r), got, tt.want)
			}
		})
	}
}

// FuzzCompare holds Relate to its contract on any three strings: it never panics,
// swapping the arguments swaps the answer, only versions in one class of the
// matrix have an order, a version is the same as itself exactly when nothing
// about it is unknown, and the order is transitive.
func FuzzCompare(f *testing.F) {
	rows := corpusRows(f)
	for i := range rows {
		f.Add(rows[i].version, rows[(i+1)%len(rows)].version, rows[(i+2)%len(rows)].version)
	}
	f.Fuzz(func(t *testing.T, sa, sb, sc string) {
		a, b, c := parsed(sa), parsed(sb), parsed(sc)

		ab, ba := Relate(a, b), Relate(b, a)
		if ba != inverse(ab) {
			t.Fatalf("Relate(%q, %q) = %s, but the other way round it is %s", sa, sb, ab, ba)
		}
		if ab != NotComparable && (matrixClass(a) != matrixClass(b) || matrixClass(a) == "unknown") {
			t.Fatalf("Relate(%q, %q) = %s, across %s and %s", sa, sb, ab, matrixClass(a), matrixClass(b))
		}
		if ab == Same && a != b {
			t.Fatalf("Relate(%q, %q) = %s, for %+v and %+v", sa, sb, ab, a, b)
		}

		// A build with a count and no commit cannot be told from another one.
		self := NotComparable
		if matrixClass(a) == "canonical" || (matrixClass(a) != "unknown" && a.SHA != "") {
			self = Same
		}
		if got := Relate(a, a); got != self {
			t.Fatalf("Relate(%q, %q) = %s, want %s", sa, sa, got, self)
		}

		bc, ac := Relate(b, c), Relate(a, c)
		if ab == NotComparable || bc == NotComparable {
			return
		}
		// Older then newer says nothing about the outer pair.
		want := ac
		switch {
		case ab == bc, bc == Same:
			want = ab
		case ab == Same:
			want = bc
		}
		if ac != want {
			t.Fatalf("%q is %s to %q, which is %s to %q, but the outer pair is %s, want %s", sa, ab, sb, bc, sc, ac, want)
		}
	})
}
