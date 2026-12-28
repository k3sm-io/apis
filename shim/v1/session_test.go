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

package shimv1

import (
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	runtimev1 "k3sm.io/apis/runtime/v1"
)

// TestStatusAcrossTheSessionsField decodes a StatusResponse written before the
// sessions field, one with a session, and one written after a later addition.
func TestStatusAcrossTheSessionsField(t *testing.T) {
	t.Parallel()
	older, err := proto.Marshal(&StatusResponse{ApiVersion: APIVersion, ShimPid: 3, DroppedBytes: 4})
	if err != nil {
		t.Fatal(err)
	}
	var st StatusResponse
	if err := proto.Unmarshal(older, &st); err != nil || len(st.GetSessions()) != 0 || st.GetDroppedBytes() != 4 {
		t.Errorf("older status = %v, %v", &st, err)
	}
	in := &StatusResponse{ApiVersion: APIVersion, Sessions: []*runtimev1.SessionStatus{{Name: "shell", Uid: "u-1"}}}
	b, err := proto.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(b, &st); err != nil || !proto.Equal(&st, in) {
		t.Errorf("status = %v, %v, want %v", &st, err, in)
	}
	newer := protowire.AppendVarint(protowire.AppendTag(older, 10, protowire.VarintType), 1)
	if err := proto.Unmarshal(newer, &st); err != nil || st.GetShimPid() != 3 {
		t.Errorf("newer status = %v, %v", &st, err)
	}
}
