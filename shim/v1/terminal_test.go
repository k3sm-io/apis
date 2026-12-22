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
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	runtimev1 "k3sm.io/apis/runtime/v1"
)

func sampleTerminalStatus() *TerminalStatus {
	return &TerminalStatus{
		Name: "shell", Uid: "u-1", Pid: 42, StartUnixNano: 7,
		CreatedAt: timestamppb.New(time.Unix(1000, 0)), Command: []string{"/bin/sh", "-l"},
		Size: &runtimev1.TerminalSize{Width: 120, Height: 40}, ScrollbackBytes: 1 << 20,
		FirstOffset: 100, NextOffset: 5000, Writer: &TerminalViewer{AttachmentId: "a-1", Subject: "jane", Label: "laptop"},
		Viewers: 2, IdleTtl: durationpb.New(time.Hour), PresenceRequired: true,
		Exit: &ExitStatus{ExitCode: 130, Signal: 2, FinishedAt: timestamppb.New(time.Unix(2000, 0))},
	}
}

// terminalFrames is one fully set message of every terminal kind.
func terminalFrames() []proto.Message {
	size := &runtimev1.TerminalSize{Width: 120, Height: 40}
	req := func(f isAttachTerminalRequest_Frame) proto.Message { return &AttachTerminalRequest{Frame: f} }
	resp := func(f isAttachTerminalResponse_Frame) proto.Message { return &AttachTerminalResponse{Frame: f} }
	return []proto.Message{
		&OpenTerminalRequest{
			Container: "app", Name: "shell", Command: []string{"/bin/sh"}, Size: size, ScrollbackBytes: 1 << 20,
			IdleTtl: durationpb.New(time.Hour), ExitTtl: durationpb.New(time.Minute), PresenceRequired: true,
		},
		&OpenTerminalResponse{Status: sampleTerminalStatus()},
		&EndTerminalRequest{Container: "app", Name: "shell", Uid: "u-1"},
		&EndTerminalResponse{Status: sampleTerminalStatus()},
		&StatusResponse{ApiVersion: APIVersion, Terminals: []*TerminalStatus{sampleTerminalStatus()}},
		req(&AttachTerminalRequest_Start{Start: &AttachTerminalStart{
			Container: "app", Name: "shell", Uid: "u-1", AttachmentId: "a-1", Subject: "jane",
			AllowInput: true, Claim: TerminalWriterClaim_TERMINAL_WRITER_CLAIM_IF_FREE, Label: "laptop", Size: size, ResumeOffset: proto.Uint64(0),
		}}),
		req(&AttachTerminalRequest_Input{Input: &TerminalInput{Sequence: 9, AgeMillis: 20, Data: []byte("ls\r")}}),
		req(&AttachTerminalRequest_Resize{Resize: size}),
		req(&AttachTerminalRequest_TakeWriter{TakeWriter: &TakeTerminalWriter{}}),
		req(&AttachTerminalRequest_ReleaseWriter{ReleaseWriter: &ReleaseTerminalWriter{}}),
		resp(&AttachTerminalResponse_Attached{Attached: &TerminalAttached{Status: sampleTerminalStatus(), Offset: 100, LastInputSequence: 8}}),
		resp(&AttachTerminalResponse_Output{Output: &TerminalOutput{Offset: 100, Data: []byte("$ ")}}),
		resp(&AttachTerminalResponse_Gap{Gap: &TerminalGap{From: 10, To: 100}}),
		resp(&AttachTerminalResponse_Writer{Writer: &TerminalViewer{AttachmentId: "a-1", Subject: "jane", Label: "laptop"}}),
		resp(&AttachTerminalResponse_InputAck{InputAck: &TerminalInputAck{Sequence: 9}}),
		resp(&AttachTerminalResponse_InputRefused{InputRefused: &TerminalInputRefused{Sequence: 9, Reason: TerminalRefusal_TERMINAL_REFUSAL_STALE, Written: 1}}),
		resp(&AttachTerminalResponse_Resized{Resized: size}),
		resp(&AttachTerminalResponse_Exit{Exit: &ExitStatus{ExitCode: 1}}),
		resp(&AttachTerminalResponse_Viewers{Viewers: &TerminalViewers{Viewers: []*TerminalViewer{{AttachmentId: "a-1", Subject: "jane"}, {AttachmentId: "a-2"}}}}),
	}
}

// TestTerminalMessagesRoundTrip pins the wire bytes of every terminal message (a
// length-prefixed sequence; UPDATE_GOLDEN=1 rewrites it), and decodes them back.
func TestTerminalMessagesRoundTrip(t *testing.T) {
	t.Parallel()
	frames := terminalFrames()
	var got []byte
	for _, m := range frames {
		b, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		got = protowire.AppendBytes(got, b)
	}
	path := filepath.Join("testdata", "terminal.golden.binpb")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("the terminal messages' wire bytes changed (%d bytes, want %d)", len(got), len(want))
	}
	for i, m := range frames {
		b, n := protowire.ConsumeBytes(want)
		if n < 0 {
			t.Fatalf("golden ends before message %d", i)
		}
		want = want[n:]
		back := m.ProtoReflect().New().Interface()
		if err := proto.Unmarshal(b, back); err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(back, m) {
			t.Errorf("message %d round trip:\ngot  %s\nwant %s", i, protojson.Format(back), protojson.Format(m))
		}
	}
	if len(want) != 0 {
		t.Errorf("golden holds %d bytes past the last message", len(want))
	}
}

// TestTerminalSamplesSetEveryField keeps the golden complete: a field added to a
// terminal message must be added to its sample. ResumeOffset is set to 0 there on
// purpose: resume from the start and no resume are different requests.
func TestTerminalSamplesSetEveryField(t *testing.T) {
	t.Parallel()
	seen := map[protoreflect.FullName]bool{}
	var walk func(m protoreflect.Message)
	walk = func(m protoreflect.Message) {
		m.Range(func(f protoreflect.FieldDescriptor, v protoreflect.Value) bool {
			seen[f.FullName()] = true
			switch {
			case f.Message() == nil:
			case f.IsList():
				for i := range v.List().Len() {
					walk(v.List().Get(i).Message())
				}
			default:
				walk(v.Message())
			}
			return true
		})
	}
	var kinds []protoreflect.MessageDescriptor
	for _, m := range terminalFrames() {
		walk(m.ProtoReflect())
		if d := m.ProtoReflect().Descriptor(); d.Name() != "StatusResponse" {
			kinds = append(kinds, d)
		}
	}
	for _, m := range []proto.Message{&TerminalStatus{}, &AttachTerminalStart{}, &TerminalInput{}, &TerminalAttached{}, &TerminalInputRefused{}, &TerminalViewer{}} {
		kinds = append(kinds, m.ProtoReflect().Descriptor())
	}
	for _, d := range kinds {
		for i := range d.Fields().Len() {
			if f := d.Fields().Get(i).FullName(); !seen[f] {
				t.Errorf("no sample sets %s", f)
			}
		}
	}
}

// TestStatusAcrossTheTerminalField decodes a StatusResponse written before the
// terminals field and one written after a later addition.
func TestStatusAcrossTheTerminalField(t *testing.T) {
	t.Parallel()
	older, err := proto.Marshal(&StatusResponse{ApiVersion: APIVersion, ShimPid: 3, DroppedBytes: 4})
	if err != nil {
		t.Fatal(err)
	}
	var st StatusResponse
	if err := proto.Unmarshal(older, &st); err != nil || len(st.GetTerminals()) != 0 || st.GetDroppedBytes() != 4 {
		t.Errorf("older status = %v, %v", &st, err)
	}
	newer := protowire.AppendVarint(protowire.AppendTag(older, 10, protowire.VarintType), 1)
	if err := proto.Unmarshal(newer, &st); err != nil || st.GetShimPid() != 3 {
		t.Errorf("newer status = %v, %v", &st, err)
	}
	// A frame kind this build does not know arrives as no frame, to be skipped.
	var resp AttachTerminalResponse
	unknown := protowire.AppendBytes(protowire.AppendTag(nil, 10, protowire.BytesType), nil)
	if err := proto.Unmarshal(unknown, &resp); err != nil || resp.GetFrame() != nil {
		t.Errorf("a newer frame = %v, %v", &resp, err)
	}
}
