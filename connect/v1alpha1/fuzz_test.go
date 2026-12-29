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

package connectv1alpha1

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"k3sm.io/apis/connect/wire"
)

// FuzzDecodeCreate asserts that a create is refused with one error of the package
// and no object, or yields one with no status, a known kind and its member, a
// command within its limits, a name of its own pod and container, and a spec that
// is itself accepted. Seeds live in testdata/fuzz/FuzzDecodeCreate.
func FuzzDecodeCreate(f *testing.F) {
	f.Add([]byte(`{"spec":{"kind":"terminal","podName":"web-0","container":"app","terminal":{"command":["sh"]}}}`))
	f.Add([]byte(`{"spec":{"kind":"later"}}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := DecodeCreate(data)
		if err != nil {
			if s != nil || errors.Is(err, wire.ErrInvalidSession) == errors.Is(err, ErrKindNotSupported) {
				t.Fatalf("refused with %+v, %v", s, err)
			}
			return
		}
		if !reflect.DeepEqual(s.Status, PodSessionStatus{}) {
			t.Fatalf("kept a status: %+v", s.Status)
		}
		if _, ok := LookupKind(s.Spec.Kind); !ok || !s.Spec.members()[s.Spec.Kind] {
			t.Fatalf("accepted the spec %+v", s.Spec)
		}
		if err := wire.CheckCommand(s.Spec.Terminal.Command); err != nil {
			t.Fatal(err)
		}
		if s.Name != "" {
			pod, container, _, err := wire.ParseSessionName(s.Name)
			if err != nil || pod != s.Spec.PodName || container != s.Spec.Container {
				t.Fatalf("accepted the name %q for pod %q and container %q", s.Name, s.Spec.PodName, s.Spec.Container)
			}
		}
		b, err := json.Marshal(map[string]any{"spec": s.Spec})
		if err != nil {
			t.Fatal(err)
		}
		if again, err := DecodeCreate(b); err != nil || !reflect.DeepEqual(again.Spec, s.Spec) {
			t.Fatalf("the accepted spec %s decodes to %+v, %v", b, again, err)
		}
	})
}
