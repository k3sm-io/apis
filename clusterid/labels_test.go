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
	"regexp"
	"strings"
	"testing"
)

// labelValue is the rule Kubernetes validates a label value with, next to the
// limit of 63 bytes.
var labelValue = regexp.MustCompile(`^(([A-Za-z0-9][-A-Za-z0-9_.]*)?[A-Za-z0-9])?$`)

func isLabelValue(s string) bool {
	return len(s) <= 63 && labelValue.MatchString(s)
}

func TestLabelValues(t *testing.T) {
	// The rule itself has to refuse something for the rest to mean anything.
	for _, s := range []string{"-a", "a-", "a b", "a/b", strings.Repeat("a", 64)} {
		if isLabelValue(s) {
			t.Errorf("the label value rule accepts %q", s)
		}
	}

	for _, tc := range validIDs {
		id, err := Parse(tc.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", tc.in, err)
			continue
		}
		if !isLabelValue(id.String()) {
			t.Errorf("ID %q is not a label value", id)
		}
	}

	for _, s := range []string{"a", "7", "east-1", "a--b", strings.Repeat("a", 63)} {
		name, err := ParseMemberName(s)
		if err != nil {
			t.Errorf("ParseMemberName(%q): %v", s, err)
			continue
		}
		if !isLabelValue(name.String()) {
			t.Errorf("member name %q is not a label value", name)
		}
	}
}

// TestLabelKeys pins the keys: they are stored on Node objects, so a change of one
// is a change of the contract.
func TestLabelKeys(t *testing.T) {
	tests := []struct {
		name, got, want string
	}{
		{"LabelMemberCluster", LabelMemberCluster, "k3sm.io/member-cluster"},
		{"LabelMemberClusterID", LabelMemberClusterID, "k3sm.io/member-cluster-id"},
	}
	for _, tc := range tests {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}
