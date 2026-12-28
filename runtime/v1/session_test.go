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

package runtimev1

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func sampleSubject() *SessionSubject { return &SessionSubject{Username: "jane", Uid: "u-9"} }

func sampleAttachment() *SessionAttachment {
	return &SessionAttachment{AttachmentId: "a-1", Subject: sampleSubject(), Label: "laptop"}
}

func sampleTerminalOptions() *TerminalOptions {
	return &TerminalOptions{Command: []string{"/bin/sh", "-l"}, Size: &TerminalSize{Width: 80, Height: 24}}
}

func sampleSessionStatus() *SessionStatus {
	return &SessionStatus{
		Name: "shell", Uid: "u-1", PodId: "p-1", Container: "app",
		CreatedAt: timestamppb.New(time.Unix(1000, 0)), OpenedBy: sampleSubject(),
		ReplayBytes: 1 << 20, IdleTtl: durationpb.New(time.Hour), PresenceRequired: true,
		Phase: SessionPhase_SESSION_PHASE_ENDED, EndReason: SessionEndReason_SESSION_END_REASON_COMMAND_EXITED,
		Exit:        &SessionExit{ExitCode: 130, Signal: 2, FinishedAt: timestamppb.New(time.Unix(2000, 0))},
		Attachments: 2, LastAttachedAt: timestamppb.New(time.Unix(1500, 0)),
		Seats:      []*SessionSeat{{Name: "writer", Holder: sampleAttachment()}},
		NextOffset: 5000, ReplayBytesHeld: 4900, BytesDropped: 100, Gaps: 3, FramesRefused: 4, FramesUnknown: 5,
		Pid: 42, StartUnixNano: 7, Kind: "terminal",
		Detail: &SessionStatus_Terminal{Terminal: &TerminalDetail{
			Options: sampleTerminalOptions(), Size: &TerminalSize{Width: 120, Height: 40},
		}},
	}
}

// sessionMessages is one fully set message of every session kind. The order is
// the golden's.
func sessionMessages() []proto.Message {
	size := &TerminalSize{Width: 120, Height: 40}
	req := func(f isAttachSessionRequest_Frame) proto.Message { return &AttachSessionRequest{Frame: f} }
	resp := func(f isAttachSessionResponse_Frame) proto.Message { return &AttachSessionResponse{Frame: f} }
	return []proto.Message{
		&OpenSessionRequest{
			PodId: "p-1", Container: "app", Name: "shell", ReplayBytes: 1 << 20,
			IdleTtl: durationpb.New(time.Hour), ExitTtl: durationpb.New(time.Minute), PresenceRequired: true,
			OpenedBy: sampleSubject(), Options: &OpenSessionRequest_Terminal{Terminal: sampleTerminalOptions()},
		},
		&OpenSessionResponse{Status: sampleSessionStatus()},
		&EndSessionRequest{PodId: "p-1", Container: "app", Name: "shell", Uid: "u-1"},
		&EndSessionResponse{Status: sampleSessionStatus()},
		&ListSessionsRequest{PodId: "p-1", Container: "app"},
		&ListSessionsResponse{Sessions: []*SessionStatus{sampleSessionStatus()}},
		req(&AttachSessionRequest_Start{Start: &AttachSessionStart{
			PodId: "p-1", Container: "app", Name: "shell", Uid: "u-1", Subject: sampleSubject(), AttachmentId: "a-1",
			AllowInput: true, ResumeOffset: proto.Uint64(0), Label: "laptop",
			SeatClaim: &SessionSeatClaim{Name: "writer", Mode: SessionSeatClaimMode_SESSION_SEAT_CLAIM_MODE_IF_FREE},
		}}),
		req(&AttachSessionRequest_Data{Data: &SessionInput{Sequence: 9, AgeMillis: 20, Data: []byte("ls\r")}}),
		req(&AttachSessionRequest_TakeSeat{TakeSeat: &TakeSessionSeat{Name: "writer"}}),
		req(&AttachSessionRequest_ReleaseSeat{ReleaseSeat: &ReleaseSessionSeat{Name: "writer"}}),
		req(&AttachSessionRequest_CloseInput{CloseInput: &CloseSessionInput{}}),
		&AttachSessionRequest{KindFrame: &AttachSessionRequest_Terminal{Terminal: &TerminalFrame{Frame: &TerminalFrame_Resize{Resize: size}}}},
		resp(&AttachSessionResponse_Attached{Attached: &SessionAttached{Status: sampleSessionStatus(), Offset: 100, LastInputSequence: 8}}),
		resp(&AttachSessionResponse_Data{Data: &SessionOutput{Offset: 100, Data: []byte("$ ")}}),
		resp(&AttachSessionResponse_Gap{Gap: &SessionGap{From: 10, To: 100}}),
		resp(&AttachSessionResponse_Attachments{Attachments: &SessionAttachments{Attachments: []*SessionAttachment{sampleAttachment(), {AttachmentId: "a-2"}}}}),
		resp(&AttachSessionResponse_Seat{Seat: &SessionSeat{Name: "writer", Holder: sampleAttachment()}}),
		resp(&AttachSessionResponse_Ack{Ack: &SessionAck{Sequence: 9}}),
		resp(&AttachSessionResponse_Refused{Refused: &SessionRefused{Sequence: 9, Reason: SessionRefusal_SESSION_REFUSAL_STALE, Written: 1, Seat: "writer"}}),
		resp(&AttachSessionResponse_Exit{Exit: &SessionEnded{Exit: &SessionExit{ExitCode: 1}, EndReason: SessionEndReason_SESSION_END_REASON_COMMAND_EXITED}}),
		&AttachSessionResponse{KindFrame: &AttachSessionResponse_Terminal{Terminal: &TerminalFrame{Frame: &TerminalFrame_Resized{Resized: size}}}},
	}
}

// TestSessionMessagesRoundTrip pins the wire bytes of every session message (a
// length-prefixed sequence; UPDATE_GOLDEN=1 rewrites it), and decodes them back.
func TestSessionMessagesRoundTrip(t *testing.T) {
	t.Parallel()
	msgs := sessionMessages()
	var got []byte
	for _, m := range msgs {
		b, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		got = protowire.AppendBytes(got, b)
	}
	path := filepath.Join("testdata", "session.golden.binpb")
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
		t.Fatalf("the session messages' wire bytes changed (%d bytes, want %d)", len(got), len(want))
	}
	for i, m := range msgs {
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

// TestSessionSamplesSetEveryField keeps the golden complete: a field added to a
// session message must be added to its sample. ResumeOffset is set to 0 there on
// purpose: resume from the start and no resume are different requests.
func TestSessionSamplesSetEveryField(t *testing.T) {
	t.Parallel()
	seen := map[protoreflect.FullName]bool{}
	reached := map[protoreflect.FullName]protoreflect.MessageDescriptor{}
	var walk func(m protoreflect.Message)
	walk = func(m protoreflect.Message) {
		reached[m.Descriptor().FullName()] = m.Descriptor()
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
	for _, m := range sessionMessages() {
		walk(m.ProtoReflect())
	}
	for _, d := range reached {
		if d.ParentFile() != File_runtime_v1_runtime_proto {
			continue // a well-known type
		}
		for i := range d.Fields().Len() {
			if f := d.Fields().Get(i).FullName(); !seen[f] {
				t.Errorf("no sample sets %s", f)
			}
		}
	}
}

// TestSessionRPCs pins the names and shapes of the Runtime service's RPCs. The
// wire baseline does not notice a removed or renamed RPC.
func TestSessionRPCs(t *testing.T) {
	t.Parallel()
	fd := File_runtime_v1_runtime_proto
	methods := fd.Services().ByName("Runtime").Methods()
	names := []protoreflect.Name{
		"CreatePod", "DeletePod", "UpdatePod", "WatchPodStatus", "GetPodStatus", "GetLogs", "Exec", "Attach",
		"PortForward", "GetRuntimeInfo", "ListPodStats", "RestartContainer", "StartContainer", "ReopenContainerLog",
		"StopContainer", "OpenSession", "AttachSession", "EndSession", "ListSessions",
	}
	if methods.Len() != len(names) {
		t.Errorf("Runtime has %d RPCs, want %d", methods.Len(), len(names))
	}
	for _, name := range names {
		if methods.ByName(name) == nil {
			t.Errorf("Runtime.%s is gone", name)
		}
	}
	for _, tc := range []struct {
		name   protoreflect.Name
		stream bool
	}{{"OpenSession", false}, {"AttachSession", true}, {"EndSession", false}, {"ListSessions", false}} {
		m := methods.ByName(tc.name)
		if m == nil {
			continue
		}
		if m.IsStreamingClient() != tc.stream || m.IsStreamingServer() != tc.stream {
			t.Errorf("%s streaming = client:%v server:%v, want %v for both", tc.name, m.IsStreamingClient(), m.IsStreamingServer(), tc.stream)
		}
		if in, out := m.Input().Name(), m.Output().Name(); in != tc.name+"Request" || out != tc.name+"Response" {
			t.Errorf("%s(%s) returns %s", tc.name, in, out)
		}
	}
}

// TestSessionNumbersAreFixed pins the numbers of the oneof members that name a
// kind or a frame.
func TestSessionNumbersAreFixed(t *testing.T) {
	t.Parallel()
	msgs := File_runtime_v1_runtime_proto.Messages()
	for _, tc := range []struct {
		message, oneof protoreflect.Name
		fields         map[protoreflect.Name]protoreflect.FieldNumber
	}{
		{"OpenSessionRequest", "options", map[protoreflect.Name]protoreflect.FieldNumber{"terminal": 20}},
		{"SessionStatus", "detail", map[protoreflect.Name]protoreflect.FieldNumber{"terminal": 40}},
		{"AttachSessionRequest", "kind_frame", map[protoreflect.Name]protoreflect.FieldNumber{"terminal": 20}},
		{"AttachSessionResponse", "kind_frame", map[protoreflect.Name]protoreflect.FieldNumber{"terminal": 20}},
		{"AttachSessionRequest", "frame", map[protoreflect.Name]protoreflect.FieldNumber{
			"start": 1, "data": 2, "take_seat": 3, "release_seat": 4, "close_input": 5,
		}},
		{"AttachSessionResponse", "frame", map[protoreflect.Name]protoreflect.FieldNumber{
			"attached": 1, "data": 2, "gap": 3, "attachments": 4, "seat": 5, "ack": 6, "refused": 7, "exit": 8,
		}},
		{"TerminalFrame", "frame", map[protoreflect.Name]protoreflect.FieldNumber{"resize": 1, "resized": 2}},
	} {
		fields := msgs.ByName(tc.message).Oneofs().ByName(tc.oneof).Fields()
		if fields.Len() != len(tc.fields) {
			t.Errorf("%s.%s has %d members, want %d", tc.message, tc.oneof, fields.Len(), len(tc.fields))
		}
		for name, number := range tc.fields {
			if f := fields.ByName(name); f == nil || f.Number() != number {
				t.Errorf("%s.%s.%s is not number %d", tc.message, tc.oneof, name, number)
			}
		}
	}
}

// TestStatusNamesAKindTheReaderDoesNotKnow decodes a status whose detail is a
// member that this version does not have: kind still names it.
func TestStatusNamesAKindTheReaderDoesNotKnow(t *testing.T) {
	t.Parallel()
	b, err := proto.Marshal(&SessionStatus{Name: "copy", Kind: "later"})
	if err != nil {
		t.Fatal(err)
	}
	b = protowire.AppendBytes(protowire.AppendTag(b, 41, protowire.BytesType), nil)
	var st SessionStatus
	if err := proto.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	if st.GetDetail() != nil || st.GetKind() != "later" {
		t.Errorf("status = %v, want no detail and the kind later", &st)
	}
	if n := st.ProtoReflect().Descriptor().Fields().ByName("kind").Number(); n != 24 {
		t.Errorf("SessionStatus.kind is number %d, want 24", n)
	}
	full := sampleSessionStatus()
	m := full.ProtoReflect()
	if f := m.WhichOneof(m.Descriptor().Oneofs().ByName("detail")); f == nil || string(f.Name()) != full.GetKind() {
		t.Errorf("the sample's kind %q is not the name of its detail", full.GetKind())
	}
}

func TestSessionKind(t *testing.T) {
	t.Parallel()
	known := &OpenSessionRequest{Options: &OpenSessionRequest_Terminal{Terminal: &TerminalOptions{}}}
	if kind, err := known.SessionKind(); err != nil || kind != "terminal" {
		t.Errorf("SessionKind = %q, %v", kind, err)
	}
	for name, req := range map[string]*OpenSessionRequest{"unset": {Name: "shell"}, "nil": nil} {
		if kind, err := req.SessionKind(); status.Code(err) != codes.Unimplemented || kind != "" {
			t.Errorf("%s: SessionKind = %q, %v, want UNIMPLEMENTED", name, kind, err)
		}
	}
}
