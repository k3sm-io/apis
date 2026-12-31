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
	"strings"
	"testing"
)

// corpusRow is one case of Corpus.
type corpusRow struct {
	class, version string
}

// corpusRows returns the cases of Corpus.
func corpusRows(tb testing.TB) []corpusRow {
	tb.Helper()
	var rows []corpusRow
	for line := range strings.Lines(Corpus) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		class, version, ok := strings.Cut(line, " ")
		if !ok || version == "" {
			tb.Fatalf("corpus line %q is not a class and a version", line)
		}
		rows = append(rows, corpusRow{class, version})
	}
	if len(rows) == 0 {
		tb.Fatal("the corpus holds no case; the go:embed directive did not match")
	}
	return rows
}

func TestBuildVersionCorpus(t *testing.T) {
	// The class names the corpus may use, and the tier word of each.
	tiers := map[string]string{
		"release":        "release",
		"candidate":      "rc",
		"candidate-zero": "rc",
		"roll":           "rc",
		"full":           "full",
		"test":           "test",
		"unknown":        "",
	}
	seen := map[string]bool{}
	for _, row := range corpusRows(t) {
		seen[row.class] = true
		t.Run(row.version, func(t *testing.T) {
			tier, ok := tiers[row.class]
			if !ok {
				t.Fatalf("the corpus names an unknown class %q", row.class)
			}
			v, err := Parse(row.version)
			if got := v.Class.String(); got != row.class {
				t.Fatalf("Parse(%q) class = %s (error %v), want %s", row.version, got, err, row.class)
			}
			if got := v.Tier(); got != tier {
				t.Errorf("Parse(%q).Tier() = %q, want %q", row.version, got, tier)
			}
			if row.class == "unknown" {
				if err == nil {
					t.Errorf("Parse(%q) gave no error for an unknown version", row.version)
				}
				if v != (Version{}) {
					t.Errorf("Parse(%q) = %+v, want the zero Version", row.version, v)
				}
				return
			}
			if err != nil {
				t.Errorf("Parse(%q) error = %v, want nil", row.version, err)
			}
			// The canonical spelling drops the "v" and joins the tail by "+".
			want := strings.TrimPrefix(row.version, "v")
			if v.SHA != "" {
				want = strings.Replace(want, "."+v.SHA, "+"+v.SHA, 1)
			}
			if got := v.String(); got != want {
				t.Errorf("Parse(%q).String() = %q, want %q", row.version, got, want)
			}
			again, err := Parse(v.String())
			if err != nil || again != v {
				t.Errorf("Parse(%q) = %+v, %v, want %+v", v.String(), again, err, v)
			}
		})
	}
	for class := range tiers {
		if !seen[class] {
			t.Errorf("the corpus holds no case of class %s", class)
		}
	}
}

func TestParseFields(t *testing.T) {
	tests := []struct {
		in   string
		want Version
	}{
		{"v1.2.3", Version{Class: ClassRelease, Major: 1, Minor: 2, Patch: 3}},
		{"1.2.3-rc.4", Version{Class: ClassCandidate, Major: 1, Minor: 2, Patch: 3, Candidate: 4}},
		{"1.2.3-rc.0", Version{Class: ClassCandidateZero, Major: 1, Minor: 2, Patch: 3}},
		{"1.2.3-rc.0.57", Version{Class: ClassRoll, Major: 1, Minor: 2, Patch: 3, Count: 57}},
		{"1.2.3-rc.0.57+0eda966a1b2c", Version{Class: ClassRoll, Major: 1, Minor: 2, Patch: 3, Count: 57, SHA: "0eda966a1b2c"}},
		{"1.2.3-rc.0.57.0eda966a1b2c", Version{Class: ClassRoll, Major: 1, Minor: 2, Patch: 3, Count: 57, SHA: "0eda966a1b2c"}},
		{"1.2.3-full.57.012345678901", Version{Class: ClassFull, Major: 1, Minor: 2, Patch: 3, Count: 57, SHA: "012345678901"}},
		{"1.2.3-test.0+2eda966a1b2c.dirty", Version{Class: ClassTest, Major: 1, Minor: 2, Patch: 3, SHA: "2eda966a1b2c", Dirty: true}},
		{"1.2.3-test.0.2eda966a1b2c.dirty", Version{Class: ClassTest, Major: 1, Minor: 2, Patch: 3, SHA: "2eda966a1b2c", Dirty: true}},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := Parse(tt.in)
			if err != nil || got != tt.want {
				t.Errorf("Parse(%q) = %+v, %v, want %+v", tt.in, got, err, tt.want)
			}
		})
	}
}

func TestParseLimits(t *testing.T) {
	const core = "1.2.3-"
	tests := []struct {
		name string
		in   string
		want error // nil: the version is known
	}{
		{"128 bytes", core + strings.Repeat("a", maxBytes-len(core)), ErrMalformed},
		{"129 bytes", core + strings.Repeat("a", maxBytes+1-len(core)), ErrLimit},
		{"8 identifiers", core + "a.b.c.d.e.f.g.h", ErrMalformed},
		{"9 identifiers", core + "a.b.c.d.e.f.g.h.i", ErrLimit},
		{"8 identifiers with the tail", core + "a.b.c.d.e.f+g.h", ErrMalformed},
		{"9 identifiers with the tail", core + "a.b.c.d.e.f+g.h.i", ErrLimit},
		{"9-digit major", "999999999.0.0", nil},
		{"10-digit major", "1000000000.0.0", ErrLimit},
		{"9-digit minor", "0.999999999.0", nil},
		{"10-digit minor", "0.1000000000.0", ErrLimit},
		{"9-digit patch", "0.0.999999999", nil},
		{"10-digit patch", "0.0.1000000000", ErrLimit},
		{"past a uint64", "99999999999999999999.0.0", ErrLimit},
		{"4-digit candidate", core + "rc.9999", nil},
		{"5-digit candidate", core + "rc.10000", ErrLimit},
		{"9-digit roll count", core + "rc.0.999999999", nil},
		{"10-digit roll count", core + "rc.0.1000000000", ErrLimit},
		{"9-digit full count", core + "full.999999999", nil},
		{"10-digit full count", core + "full.1000000000", ErrLimit},
		{"9-digit test count", core + "test.999999999", nil},
		{"10-digit test count", core + "test.1000000000", ErrLimit},
		{"zero", "0.0.0-full.0", nil},
		{"leading zero in the core", "1.02.3", ErrMalformed},
		{"leading zero in the candidate", core + "rc.01", ErrMalformed},
		{"leading zero in the count", core + "full.01", ErrMalformed},
		{"11-digit commit", core + "full.1+2eda966a1b2", ErrMalformed},
		{"12-digit commit", core + "full.1+2eda966a1b2c", nil},
		{"13-digit commit", core + "full.1+2eda966a1b2c3", ErrMalformed},
		{"outside ASCII", core + "full.1\u00e9", ErrLimit},
		{"not UTF-8", core + "full.1\xff", ErrLimit},
		{"NUL", core + "full.1\x00", ErrMalformed},
		{"trailing newline", "1.2.3\n", ErrMalformed},
		{"empty", "", ErrMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := Parse(tt.in)
			if !errors.Is(err, tt.want) {
				t.Errorf("Parse(%q) error = %v, want %v", tt.in, err, tt.want)
			}
			if known := v.Class != ClassUnknown; known != (tt.want == nil) {
				t.Errorf("Parse(%q) class = %s with error %v", tt.in, v.Class, err)
			}
		})
	}
}

func TestParseOldForms(t *testing.T) {
	tests := []struct {
		in   string
		want error
	}{
		{"dev", ErrUnstamped},
		{"dev+dirty", ErrUnstamped},
		{"dev.dirty", ErrUnstamped},
		{"v0.0.0-unknown", ErrUnstamped},
		{"0.1.0-dev.2eda966a1b2c", ErrOldDev},
		{"0.1.0-dev.2eda966a1b2c.dirty", ErrOldDev},
		{"0.3.2-snapshot-2eda966", ErrOldDev},
		{"v0.0.0-20261015120000-0123456789ab", ErrPseudoVersion},
		{"v0.3.2-0.20261015120000-0123456789ab", ErrPseudoVersion},
		{"v0.3.2-0.20261015120000-0123456789ab+dirty", ErrPseudoVersion},
		{"v0.3.2-0.20261015120000-0123456789ab.dirty", ErrPseudoVersion},
		{"v0.3.2-rc.1.0.20261015120000-0123456789ab", ErrPseudoVersion},
		{"v0.3.2-rc.0.0.20261015120000-0123456789ab", ErrPseudoVersion},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			v, err := Parse(tt.in)
			if !errors.Is(err, tt.want) {
				t.Errorf("Parse(%q) error = %v, want %v", tt.in, err, tt.want)
			}
			if v != (Version{}) {
				t.Errorf("Parse(%q) = %+v, want the zero Version", tt.in, v)
			}
		})
	}
}

// FuzzParse holds Parse to its contract on any input: it never panics, it knows
// nothing over the length limit, an error and ClassUnknown come together, and a
// known version survives a round trip through String.
func FuzzParse(f *testing.F) {
	for _, row := range corpusRows(f) {
		f.Add(row.version)
	}
	f.Fuzz(func(t *testing.T, s string) {
		v, err := Parse(s)
		if (err != nil) != (v.Class == ClassUnknown) {
			t.Fatalf("Parse(%q) class = %s with error %v", s, v.Class, err)
		}
		if len(s) > maxBytes && v.Class != ClassUnknown {
			t.Fatalf("Parse of %d bytes gave class %s, want unknown", len(s), v.Class)
		}
		if err != nil {
			return
		}
		again, err := Parse(v.String())
		if err != nil {
			t.Fatalf("Parse(%q) of the canonical spelling of %q: %v", v.String(), s, err)
		}
		if again != v {
			t.Fatalf("Parse(%q) = %+v, want %+v (from %q)", v.String(), again, v, s)
		}
	})
}
