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
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"

	runtimev1 "k3sm.io/apis/runtime/v1"
)

func ptr[T any](v T) *T { return &v }

func sampleAttachment() *SessionAttachment {
	return &SessionAttachment{Subject: &SessionSubject{Username: "jane", UID: "u-9"}, AttachmentID: "a-1", Label: "laptop"}
}

// sampleSession has every field set to a non-zero value, so the golden and the
// deep-copy check cover every field. A field added to the types belongs here.
func sampleSession() *PodSession {
	at := metav1.NewTime(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	return &PodSession{
		TypeMeta:   metav1.TypeMeta{APIVersion: "connect.k3sm.io/v1alpha1", Kind: "PodSession"},
		ObjectMeta: metav1.ObjectMeta{Name: "web-0.app.shell", Namespace: "default", UID: "u-1", CreationTimestamp: at},
		Spec: PodSessionSpec{
			Kind:             KindTerminal,
			PodName:          "web-0",
			Container:        "app",
			IdleTTL:          &metav1.Duration{Duration: time.Hour},
			PresenceRequired: true,
			ReplayBytes:      ptr(int64(DefaultReplayBytes)),
			Terminal:         &TerminalSpec{Command: []string{"/bin/sh", "-l"}, Columns: 80, Rows: 24},
		},
		Status: PodSessionStatus{
			Phase:           PodSessionEnded,
			NodeName:        "node-1",
			OpenedBy:        &SessionSubject{Username: "jane", UID: "u-9"},
			Attachments:     2,
			Seats:           []SessionSeat{{Name: SeatWriter, Holder: sampleAttachment()}},
			Exit:            &SessionExit{Code: 130, FinishedAt: at},
			EndReason:       EndReasonCommandExited,
			LastAttachedAt:  &at,
			ReplayBytesHeld: 4900,
			BytesDropped:    100,
			Gaps:            3,
			FramesRefused:   4,
			FramesUnknown:   5,
			Terminal:        &TerminalStatus{Columns: 120, Rows: 40},
		},
	}
}

func sampleOptions() *PodSessionAttachOptions {
	return &PodSessionAttachOptions{
		TypeMeta:     metav1.TypeMeta{APIVersion: "connect.k3sm.io/v1alpha1", Kind: "PodSessionAttachOptions"},
		AttachmentID: "a-1", Input: true, Label: "laptop", Seat: SeatWriter, SeatClaim: SeatClaimIfFree,
		SessionUID: "u-1", ResumeOffset: ptr(int64(4096)),
	}
}

// golden compares got with a testdata file, or rewrites it under UPDATE_GOLDEN=1.
func golden(t *testing.T, name string, got []byte) []byte {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := fixture(t, name)
	if !bytes.Equal(got, want) {
		t.Errorf("%s changed; UPDATE_GOLDEN=1 accepts it\ngot:\n%s\nwant:\n%s", path, got, want)
	}
	return want
}

// fixture reads a testdata file.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func indent(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

func TestScheme(t *testing.T) {
	t.Parallel()
	s := runtime.NewScheme()
	if err := AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	for kind, obj := range map[string]runtime.Object{
		"PodSession":              &PodSession{},
		"PodSessionList":          &PodSessionList{},
		"PodSessionAttachOptions": &PodSessionAttachOptions{},
		"ConnectionKind":          &ConnectionKind{},
		"ConnectionKindList":      &ConnectionKindList{},
	} {
		gvks, _, err := s.ObjectKinds(obj)
		want := schema.GroupVersionKind{Group: "connect.k3sm.io", Version: "v1alpha1", Kind: kind}
		if err != nil || len(gvks) != 1 || gvks[0] != want {
			t.Errorf("%s registered as %v (%v), want %v", kind, gvks, err, want)
		}
	}
	if got := Resource(ResourcePodSessions).String(); got != "podsessions.connect.k3sm.io" {
		t.Errorf("Resource = %q", got)
	}
	if got := Resource(ResourceConnectionKinds).String(); got != "connectionkinds.connect.k3sm.io" {
		t.Errorf("Resource = %q", got)
	}
}

// TestPodSessionGoldenRoundTripAndUnknownKindRefused pins the JSON of every type,
// and what this version does with the messages of a later one (testdata/next): it
// refuses at open, drops and counts on a stream, and ignores on a read.
func TestPodSessionGoldenRoundTripAndUnknownKindRefused(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		file string
		in   runtime.Object
		out  runtime.Object
	}{
		{"podsession.golden.json", sampleSession(), &PodSession{}},
		{"podsessionattachoptions.golden.json", sampleOptions(), &PodSessionAttachOptions{}},
		{"connectionkind.golden.json", &ConnectionKinds()[0], &ConnectionKind{}},
	} {
		t.Run("golden/"+tc.file, func(t *testing.T) {
			want := golden(t, tc.file, indent(t, tc.in))
			if err := json.Unmarshal(want, tc.out); err != nil {
				t.Fatal(err)
			}
			if got := indent(t, tc.out); !bytes.Equal(got, want) {
				t.Errorf("round trip:\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}

	t.Run("open/known kind", func(t *testing.T) {
		s, err := DecodeCreate(fixture(t, "podsession.golden.json"))
		if err != nil {
			t.Fatal(err)
		}
		if s.Spec.Kind != KindTerminal || s.Spec.Terminal == nil || s.Name != "web-0.app.shell" {
			t.Errorf("decoded %+v", s)
		}
		if !reflect.DeepEqual(s.Status, PodSessionStatus{}) {
			t.Errorf("a client's status was kept: %+v", s.Status)
		}
	})

	// The fixture holds fields this version does not know as well as a kind it
	// does not know: the kind decides the answer.
	t.Run("open/unknown kind", func(t *testing.T) {
		_, err := DecodeCreate(fixture(t, "next/podsession-unknown-kind.json"))
		if !errors.Is(err, ErrKindNotSupported) || errors.Is(err, ErrInvalidSession) {
			t.Errorf("DecodeCreate = %v, want ErrKindNotSupported", err)
		}
	})

	t.Run("open/unknown field of a known kind", func(t *testing.T) {
		for name, spec := range map[string]string{
			"common":   `{"kind":"terminal","podName":"web-0","container":"app","terminal":{"command":["sh"]},"later":1}`,
			"per kind": `{"kind":"terminal","podName":"web-0","container":"app","terminal":{"command":["sh"],"later":1}}`,
			"no kind":  `{"podName":"web-0","container":"app"}`,
		} {
			_, err := DecodeCreate([]byte(`{"spec":` + spec + `}`))
			if !errors.Is(err, ErrInvalidSession) || errors.Is(err, ErrKindNotSupported) {
				t.Errorf("%s: DecodeCreate = %v, want ErrInvalidSession", name, err)
			}
		}
	})

	t.Run("open/unknown oneof member", func(t *testing.T) {
		b, err := proto.Marshal(&runtimev1.OpenSessionRequest{PodId: "p-1", Container: "app", Name: "copy"})
		if err != nil {
			t.Fatal(err)
		}
		b = protowire.AppendBytes(protowire.AppendTag(b, 21, protowire.BytesType), []byte{0x0a, 1, 'x'})
		var req runtimev1.OpenSessionRequest
		if err := proto.Unmarshal(b, &req); err != nil {
			t.Fatal(err)
		}
		if kind, err := req.SessionKind(); status.Code(err) != codes.Unimplemented {
			t.Errorf("SessionKind = %q, %v, want UNIMPLEMENTED", kind, err)
		}
	})

	t.Run("stream/unknown frame", func(t *testing.T) {
		// Both messages keep 21 for the kind after the terminal one.
		b := protowire.AppendBytes(protowire.AppendTag(nil, 21, protowire.BytesType), nil)
		var req runtimev1.AttachSessionRequest
		if err := proto.Unmarshal(b, &req); err != nil || req.GetFrame() != nil || req.GetKindFrame() != nil {
			t.Errorf("a newer request frame = %v, %v, want neither oneof set", &req, err)
		}
		var resp runtimev1.AttachSessionResponse
		if err := proto.Unmarshal(b, &resp); err != nil || resp.GetFrame() != nil || resp.GetKindFrame() != nil {
			t.Errorf("a newer response frame = %v, %v, want neither oneof set", &resp, err)
		}
	})

	t.Run("stream/unknown channel and control type", func(t *testing.T) {
		r := NewReceiver(KindTerminal, ToClient)
		unknown := [][]byte{
			Frame(2, nil), Frame(6, []byte("x")), Frame(16, []byte("x")), Frame(255, nil),
			Frame(ChannelControl, []byte(`{"type":"later","new":{"a":1}}`)),
			// Fields that this version knows, in a shape it does not.
			Frame(ChannelControl, []byte(`{"type":"later","exit":"x"}`)),
			Frame(ChannelControl, []byte(`{"type":"later","offset":-1}`)),
		}
		for i, msg := range unknown {
			if _, _, known, err := r.Receive(msg); known || err != nil || r.Unknown() != i+1 {
				t.Errorf("message %d: known %v, %v, counted %d", i, known, err, r.Unknown())
			}
		}
		// The stream lives on, and a new field of a known type changes nothing.
		ack := Frame(ChannelControl, []byte(`{"type":"ack","sequence":3,"new":true}`))
		ch, payload, known, err := r.Receive(ack)
		if err != nil || !known || ch != ChannelControl || r.Unknown() != len(unknown) {
			t.Fatalf("a known message after unknown ones: channel %d, known %v, %v", ch, known, err)
		}
		if c, err := ParseControl(payload); err != nil || c.Type != ControlAck || c.Sequence != 3 {
			t.Errorf("control = %+v, %v", c, err)
		}
		for r.Unknown() < MaxUnknownFrames {
			if _, _, _, err := r.Receive(unknown[0]); err != nil {
				t.Fatalf("unknown message %d: %v", r.Unknown(), err)
			}
		}
		if _, _, _, err := r.Receive(unknown[0]); !errors.Is(err, ErrTooManyUnknownFrames) {
			t.Errorf("one past the limit: %v, want ErrTooManyUnknownFrames", err)
		}
	})

	t.Run("read/list with an unknown kind", func(t *testing.T) {
		var l PodSessionList
		if err := json.Unmarshal(fixture(t, "next/podsessionlist.json"), &l); err != nil {
			t.Fatal(err)
		}
		if len(l.Items) != 2 {
			t.Fatalf("%d items, want 2", len(l.Items))
		}
		if s := l.Items[0]; s.Spec.Kind != "later" || s.Spec.PodName != "web-0" || s.Status.Phase != "Paused" || s.Status.Attachments != 1 {
			t.Errorf("the newer kind = %+v", s)
		}
		if s := l.Items[1]; s.Spec.Kind != KindTerminal || s.Spec.Terminal == nil || s.Status.Terminal == nil {
			t.Errorf("the known kind = %+v", s)
		}
	})
}

func TestDeepCopyIsIndependent(t *testing.T) {
	t.Parallel()
	list := &PodSessionList{Items: []PodSession{*sampleSession()}}
	c := list.DeepCopyObject().(*PodSessionList)
	if !reflect.DeepEqual(c, list) {
		t.Fatal("the copy differs")
	}
	s := &c.Items[0]
	s.Spec.IdleTTL.Duration = 1
	*s.Spec.ReplayBytes = 1
	s.Spec.Terminal.Command[0] = "x"
	s.Spec.Terminal.Rows = 1
	s.Status.OpenedBy.Username = "x"
	s.Status.Seats[0].Holder.Subject.UID = "x"
	s.Status.Seats[0].Holder.Label = "x"
	s.Status.Seats[0].Name = "x"
	s.Status.Exit.Code = 1
	s.Status.LastAttachedAt.Time = time.Time{}
	s.Status.Terminal.Rows = 1
	if !reflect.DeepEqual(&list.Items[0], sampleSession()) {
		t.Error("changing the copy changed the original")
	}
	o := sampleOptions()
	*o.DeepCopy().ResumeOffset = 1
	if !reflect.DeepEqual(o, sampleOptions()) {
		t.Error("changing the copied options changed the original")
	}
	// The table is static: a caller cannot change it through what it was given.
	k, ok := LookupKind(KindTerminal)
	if !ok {
		t.Fatal("the terminal kind is missing")
	}
	k.Seats[0].Capacity = 9
	k.InputExpiry.Duration = 1
	k.Channels[0] = 9
	ConnectionKinds()[0].Name = "x"
	if again, ok := LookupKind(KindTerminal); !ok || again.Seats[0].Capacity != 1 || again.InputExpiry.Duration != TerminalInputExpiry || again.Channels[0] != 4 {
		t.Errorf("the table changed: %+v", again)
	}
}

// TestKindTable checks each row against the channel plan and the runtime
// contract, whose oneofs name a kind by the same word.
func TestKindTable(t *testing.T) {
	t.Parallel()
	if _, ok := LookupKind("later"); ok {
		t.Error("an unknown kind was found")
	}
	owner := map[int32]string{}
	names := map[string]bool{}
	for _, k := range ConnectionKinds() {
		if k.Name == "" || names[k.Name] {
			t.Errorf("kind name %q is empty or used twice", k.Name)
		}
		names[k.Name] = true
		for _, c := range k.Channels {
			if c != int32(ChannelResize) && (c < 16 || c > 127) {
				t.Errorf("%s owns channel %d, outside 16 to 127", k.Name, c)
			}
			if o, ok := owner[c]; ok {
				t.Errorf("channel %d is owned by %s and %s", c, o, k.Name)
			}
			owner[c] = k.Name
			if channelDirections[Channel(c)] == 0 {
				t.Errorf("channel %d of %s has no direction", c, k.Name)
			}
		}
	}
	members := new(PodSessionSpec).members()
	if len(members) != len(names) {
		t.Errorf("the spec has members for %d kinds, the table has %d", len(members), len(names))
	}
	for name := range names {
		if _, ok := members[name]; !ok {
			t.Errorf("no member of the spec is for the kind %s", name)
		}
	}
	msgs := runtimev1.File_runtime_v1_runtime_proto.Messages()
	for _, o := range []struct{ message, oneof protoreflect.Name }{
		{"OpenSessionRequest", "options"},
		{"SessionStatus", "detail"},
		{"AttachSessionRequest", "kind_frame"},
		{"AttachSessionResponse", "kind_frame"},
	} {
		fields := msgs.ByName(o.message).Oneofs().ByName(o.oneof).Fields()
		if fields.Len() != len(names) {
			t.Errorf("%s.%s has %d kinds, the table has %d", o.message, o.oneof, fields.Len(), len(names))
		}
		for i := range fields.Len() {
			if name := string(fields.Get(i).Name()); !names[name] {
				t.Errorf("%s.%s names %q, which is not in the table", o.message, o.oneof, name)
			}
		}
	}
}

func TestSessionName(t *testing.T) {
	t.Parallel()
	label := strings.Repeat("a", 63)
	longest := strings.Repeat("p", 63) + "." + strings.Repeat("p", 61) // 125, and 2 labels with their dots make 253
	for _, tc := range []struct {
		desc, pod, container, session string
		ok                            bool
	}{
		{"plain", "web-0", "app", "shell", true},
		{"a pod name with dots", "web.v1.example", "app", "shell", true},
		{"253 characters", longest, label, label, true},
		{"254 characters", longest + "p", label, label, false},
		{"a session with a dot", "web-0", "app", "a.b", false},
		{"a container with a dot", "web-0", "a.b", "shell", false},
		{"no session", "web-0", "app", "", false},
		{"no container", "web-0", "", "shell", false},
		{"no pod", "", "app", "shell", false},
		{"upper case", "web-0", "app", "Shell", false},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			name, err := SessionName(tc.pod, tc.container, tc.session)
			if !tc.ok {
				if !errors.Is(err, ErrInvalidSession) {
					t.Errorf("SessionName = %q, %v, want ErrInvalidSession", name, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			pod, container, session, err := ParseSessionName(name)
			if err != nil || pod != tc.pod || container != tc.container || session != tc.session {
				t.Errorf("ParseSessionName(%q) = %q, %q, %q, %v", name, pod, container, session, err)
			}
		})
	}
	for _, name := range []string{"", "shell", "app.shell", ".app.shell", "web-0..shell", "web-0.app."} {
		if _, _, _, err := ParseSessionName(name); !errors.Is(err, ErrInvalidSession) {
			t.Errorf("ParseSessionName(%q) = %v, want ErrInvalidSession", name, err)
		}
	}
}

// TestNumbersAreFixed pins what the wire carries: a change here breaks every
// client and server already built.
func TestNumbersAreFixed(t *testing.T) {
	t.Parallel()
	got := []byte{byte(ChannelInput), byte(ChannelOutput), byte(ChannelStatus), byte(ChannelResize), byte(ChannelControl)}
	if !bytes.Equal(got, []byte{0, 1, 3, 4, 5}) {
		t.Errorf("channels = %v", got)
	}
	if Subprotocol != "v1.connect.k3sm.io" {
		t.Errorf("Subprotocol = %q", Subprotocol)
	}
	in := InputFrame{Sequence: 0x0102, Age: 3*time.Second + 999*time.Microsecond, Data: []byte("ls\r")}
	b, err := in.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	want := append([]byte{0, 0, 0, 0, 0, 0, 1, 2, 0, 0, 0x0b, 0xb8}, "ls\r"...)
	if !bytes.Equal(b, want) {
		t.Fatalf("input payload = %x, want %x", b, want)
	}
	ch, payload, err := ParseFrame(Frame(ChannelInput, b))
	if err != nil || ch != ChannelInput {
		t.Fatalf("ParseFrame = %d, %v", ch, err)
	}
	var out InputFrame
	if err := out.UnmarshalBinary(payload); err != nil {
		t.Fatal(err)
	}
	if out.Sequence != in.Sequence || out.Age != 3*time.Second || !bytes.Equal(out.Data, in.Data) {
		t.Errorf("decoded %+v, want %+v", out, in)
	}
}

// TestNamesAreFixed pins the words a client or a server compares.
func TestNamesAreFixed(t *testing.T) {
	t.Parallel()
	reasons := []metav1.StatusReason{
		ReasonSessionEnded, ReasonSeatHeld, ReasonPresenceRequired, ReasonResumeGap,
		ReasonPeerNotPermitted, ReasonLinkUnavailable, ReasonKindNotSupported, ReasonKindNotPermitted,
	}
	if want := []metav1.StatusReason{
		"SessionEnded", "SeatHeld", "PresenceRequired", "ResumeGap",
		"PeerNotPermitted", "LinkUnavailable", "KindNotSupported", "KindNotPermitted",
	}; !slices.Equal(reasons, want) {
		t.Errorf("reasons = %v, want %v", reasons, want)
	}
	ends := []SessionEndReason{
		EndReasonCommandExited, EndReasonContainerExited, EndReasonOOMKilled, EndReasonDeleted,
		EndReasonIdleTimeout, EndReasonShimLost, EndReasonDaemonReplaced,
	}
	if want := []SessionEndReason{
		"CommandExited", "ContainerExited", "OOMKilled", "Deleted", "IdleTimeout", "ShimLost", "DaemonReplaced",
	}; !slices.Equal(ends, want) {
		t.Errorf("end reasons = %v, want %v", ends, want)
	}
	if len(controlTypes) != 13 {
		t.Errorf("%d control types, want 13; add a new one to the golden too", len(controlTypes))
	}
}

func TestMalformedFrames(t *testing.T) {
	t.Parallel()
	var f InputFrame
	for name, err := range map[string]error{
		"empty message":  func() error { _, _, err := ParseFrame(nil); return err }(),
		"long message":   func() error { _, _, err := ParseFrame(make([]byte, MaxFrameBytes+1)); return err }(),
		"short input":    f.UnmarshalBinary(make([]byte, 11)),
		"input 0":        f.UnmarshalBinary(make([]byte, 12)),
		"long input":     f.UnmarshalBinary(append([]byte{1}, make([]byte, 12+MaxInputBytes)...)),
		"encode input 0": func() error { _, err := InputFrame{}.MarshalBinary(); return err }(),
		"encode long input": func() error {
			_, err := InputFrame{Sequence: 1, Data: make([]byte, MaxInputBytes+1)}.MarshalBinary()
			return err
		}(),
		"control not JSON":       func() error { _, err := ParseControl([]byte("{")); return err }(),
		"control without a type": func() error { _, err := ParseControl([]byte("{}")); return err }(),
	} {
		if !errors.Is(err, ErrMalformedFrame) {
			t.Errorf("%s: %v, want ErrMalformedFrame", name, err)
		}
	}
	// The largest input fills the largest message, and an age past the field is
	// capped rather than wrapped.
	b, err := InputFrame{Sequence: 1, Age: 1000 * time.Hour * 24, Data: make([]byte, MaxInputBytes)}.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	msg := Frame(ChannelInput, b)
	if len(msg) != MaxFrameBytes {
		t.Errorf("the largest input makes a message of %d bytes, want %d", len(msg), MaxFrameBytes)
	}
	if _, _, err := ParseFrame(msg); err != nil {
		t.Error(err)
	}
	if err := f.UnmarshalBinary(b); err != nil || f.Age < TerminalInputExpiry {
		t.Errorf("capped age = %v, %v", f.Age, err)
	}
}

// TestReceiver covers the messages that are taken and those that end the stream.
func TestReceiver(t *testing.T) {
	t.Parallel()
	input, err := InputFrame{Sequence: 1, Data: []byte("x")}.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	size := []byte(`{"Width":120,"Height":40}`)
	control := func(s string) []byte { return Frame(ChannelControl, []byte(s)) }
	for _, tc := range []struct {
		desc, kind string
		way        Direction
		msg        []byte
		known      bool
		err        error
	}{
		{"input", KindTerminal, ToServer, Frame(ChannelInput, input), true, nil},
		{"output", KindTerminal, ToClient, Frame(ChannelOutput, nil), true, nil},
		{"status", KindTerminal, ToClient, Frame(ChannelStatus, []byte("{}")), true, nil},
		{"resize", KindTerminal, ToServer, Frame(ChannelResize, size), true, nil},
		{"size", KindTerminal, ToClient, control(`{"type":"size"}`), true, nil},
		{"presence to the server", KindTerminal, ToServer, control(`{"type":"presence"}`), true, nil},
		{"presence to the client", KindTerminal, ToClient, control(`{"type":"presence"}`), true, nil},
		{"resize to another kind", "later", ToServer, Frame(ChannelResize, size), false, ErrForeignChannel},
		{"size to another kind", "later", ToClient, control(`{"type":"size"}`), false, nil},
		{"size to another kind, in another shape", "later", ToClient, control(`{"type":"size","size":"x"}`), false, nil},
		{"input shorter than its header", KindTerminal, ToServer, Frame(ChannelInput, input[:11]), false, ErrMalformedFrame},
		{"too long", KindTerminal, ToServer, make([]byte, MaxFrameBytes+1), false, ErrMalformedFrame},
		{"control that is not JSON", KindTerminal, ToServer, control("{"), false, ErrMalformedFrame},
		{"control whose type is not a string", KindTerminal, ToServer, control(`{"type":1}`), false, ErrMalformedFrame},
		{"known control in another shape", KindTerminal, ToClient, control(`{"type":"exit","exit":"x"}`), false, ErrMalformedFrame},
		{"output from a client", KindTerminal, ToServer, Frame(ChannelOutput, []byte("x")), false, ErrWrongDirection},
		{"status from a client", KindTerminal, ToServer, Frame(ChannelStatus, []byte("{}")), false, ErrWrongDirection},
		{"exit from a client", KindTerminal, ToServer, control(`{"type":"exit"}`), false, ErrWrongDirection},
		{"size from a client", KindTerminal, ToServer, control(`{"type":"size"}`), false, ErrWrongDirection},
		{"input from a server", KindTerminal, ToClient, Frame(ChannelInput, input), false, ErrWrongDirection},
		{"resize from a server", KindTerminal, ToClient, Frame(ChannelResize, size), false, ErrWrongDirection},
		{"takeSeat from a server", KindTerminal, ToClient, control(`{"type":"takeSeat"}`), false, ErrWrongDirection},
		{"no direction", KindTerminal, 0, Frame(ChannelOutput, nil), false, ErrWrongDirection},
		{"both directions", KindTerminal, ToServer | ToClient, Frame(ChannelOutput, nil), false, ErrWrongDirection},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			if _, _, known, err := NewReceiver(tc.kind, tc.way).Receive(tc.msg); known != tc.known || !errors.Is(err, tc.err) {
				t.Errorf("Receive = known %v, %v, want %v, %v", known, err, tc.known, tc.err)
			}
		})
	}
}

// TestDecodeCreate covers what a create may not say, and that none of the status
// a client sends is kept.
func TestDecodeCreate(t *testing.T) {
	t.Parallel()
	const (
		common = `"kind":"terminal","podName":"web-0","container":"app"`
		spec   = `"spec":{` + common + `,"terminal":{"command":["sh"]}}`
	)
	named := func(name string) string { return `{"metadata":{"name":"` + name + `"},` + spec + `}` }
	args := func(n int) string {
		return `{"spec":{` + common + `,"terminal":{"command":["sh"` + strings.Repeat(`,""`, n-1) + `]}}}`
	}
	for _, tc := range []struct {
		desc, in string
		err      error
	}{
		{"no name", `{` + spec + `}`, nil},
		{"an empty name", named(""), nil},
		{"a matching name", named("web-0.app.shell"), nil},
		{"an unknown top-level field", `{"later":1,` + spec + `}`, nil},
		{"the most elements", args(MaxCommandArgs), nil},

		{"another pod's name", named("web-1.app.shell"), ErrInvalidSession},
		{"another container's name", named("web-0.db.shell"), ErrInvalidSession},
		{"a name of another form", named("shell"), ErrInvalidSession},
		{"spec twice", `{` + spec + `,` + spec + `}`, ErrInvalidSession},
		{"spec twice, folded", `{` + spec + `,"Spec":{"podName":"db-0"}}`, ErrInvalidSession},
		{"metadata twice", `{"metadata":{},"metaData":{"name":"x"},` + spec + `}`, ErrInvalidSession},
		{"an unknown top-level field twice", `{"later":1,"later":2,` + spec + `}`, ErrInvalidSession},
		{"kind twice", `{"spec":{"kind":"terminal",` + common + `,"terminal":{"command":["sh"]}}}`, ErrInvalidSession},
		{"kind twice, folded", `{"spec":{"Kind":"later",` + common + `,"terminal":{"command":["sh"]}}}`, ErrInvalidSession},
		{"podName twice, folded", `{"spec":{` + common + `,"PODNAME":"db-0","terminal":{"command":["sh"]}}}`, ErrInvalidSession},
		// U+212A, the Kelvin sign, folds to k.
		{"kind twice, folded outside ASCII", `{"spec":{"\u212Aind":"later",` + common + `,"terminal":{"command":["sh"]}}}`, ErrInvalidSession},
		{"no member for the kind", `{"spec":{` + common + `}}`, ErrInvalidSession},
		{"a null member for the kind", `{"spec":{` + common + `,"terminal":null}}`, ErrInvalidSession},
		{"another kind's member", `{"spec":{` + common + `,"terminal":{"command":["sh"]},"later":{}}}`, ErrInvalidSession},
		{"too many elements", args(MaxCommandArgs + 1), ErrInvalidSession},
		{"no spec", `{}`, ErrInvalidSession},
		{"a null spec", `{"spec":null}`, ErrInvalidSession},
		{"not an object", `[]`, ErrInvalidSession},
		{"cut short", `{` + spec, ErrInvalidSession},
		{"a second object", `{` + spec + `}{}`, ErrInvalidSession},
		{"empty", ``, ErrInvalidSession},

		{"an unknown kind with the terminal's member", `{"spec":{"kind":"later","x":1,"terminal":{"command":["sh"]}}}`, ErrKindNotSupported},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			s, err := DecodeCreate([]byte(tc.in))
			if !errors.Is(err, tc.err) || (err == nil) != (s != nil) {
				t.Errorf("DecodeCreate = %+v, %v, want %v", s, err, tc.err)
			}
		})
	}

	t.Run("status", func(t *testing.T) {
		for _, key := range []string{"status", "Status"} {
			in := `{` + spec + `,"` + key + `":{"openedBy":{"username":"root"},"seats":[{"name":"writer","holder":{"attachmentID":"a"}}]}}`
			s, err := DecodeCreate([]byte(in))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(s.Status, PodSessionStatus{}) {
				t.Errorf("%s: a client's status was kept: %+v", key, s.Status)
			}
		}
	})

	t.Run("members", func(t *testing.T) {
		if err := checkMembers("later", map[string]bool{"later": true, KindTerminal: false}); err != nil {
			t.Error(err)
		}
		if err := checkMembers("later", map[string]bool{"later": true, KindTerminal: true}); !errors.Is(err, ErrInvalidSession) {
			t.Errorf("two members = %v, want ErrInvalidSession", err)
		}
	})
}

// TestTextLimits covers the limits of the text a client chooses.
func TestTextLimits(t *testing.T) {
	t.Parallel()
	id, label := strings.Repeat("a", MaxAttachmentIDBytes), strings.Repeat("~", MaxLabelBytes)
	for _, tc := range []struct {
		desc, id, label string
		ok              bool
	}{
		{"empty", "", "", true},
		{"the longest", id, label, true},
		{"a space", "a 1", "my laptop", true},
		{"a long ID", id + "a", "", false},
		{"a long label", "", label + "~", false},
		{"an escape in the ID", "a\x1b[2J", "", false},
		{"an escape in the label", "", "a\x1b[2J", false},
		{"a newline", "", "a\nb", false},
		{"DEL", "", "a\x7f", false},
		{"outside ASCII", "", "caf\u00e9", false},
	} {
		if err := CheckAttachment(tc.id, tc.label); (err == nil) != tc.ok || (err != nil && !errors.Is(err, ErrInvalidAttachment)) {
			t.Errorf("%s: CheckAttachment = %v, want ok %v", tc.desc, err, tc.ok)
		}
	}

	if err := CheckCommand([]string{"sh", strings.Repeat("x", MaxCommandBytes-2)}); err != nil {
		t.Errorf("the longest command: %v", err)
	}
	const secret = "hunter2"
	for desc, command := range map[string][]string{
		"too many bytes":    {secret, strings.Repeat("x", MaxCommandBytes)},
		"too many elements": append(make([]string, MaxCommandArgs), secret),
	} {
		if err := CheckCommand(command); !errors.Is(err, ErrInvalidSession) || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: CheckCommand = %v, want ErrInvalidSession without the command", desc, err)
		}
	}
}

// TestControlRoundTrip pins each control message's JSON, one per line.
func TestControlRoundTrip(t *testing.T) {
	t.Parallel()
	msgs := []Control{
		{Type: ControlAttached, SessionUID: "u-1", Kind: KindTerminal, Seats: []SessionSeat{{Name: SeatWriter, Holder: sampleAttachment()}}},
		{Type: ControlCursor, Offset: 4096, Sequence: 7},
		{Type: ControlGap, Offset: 4096, NextOffset: 8192},
		{Type: ControlAttachments, Attachments: []SessionAttachment{*sampleAttachment(), {AttachmentID: "a-2"}}},
		{Type: ControlAck, Sequence: 8},
		{Type: ControlRefused, Sequence: 9, Reason: string(ReasonSeatHeld)},
		{Type: ControlRefused, Sequence: 10, Reason: ReasonInputTooOld},
		{Type: ControlRefused, Name: SeatWriter, Reason: string(metav1.StatusReasonForbidden)},
		{Type: ControlSeat, Name: SeatWriter, Holder: sampleAttachment()},
		{Type: ControlSeat, Name: SeatWriter},
		{Type: ControlTakeSeat, Name: SeatWriter},
		{Type: ControlReleaseSeat, Name: SeatWriter},
		{Type: ControlCloseInput},
		{Type: ControlPresence},
		{Type: ControlExit, Exit: &SessionExit{Code: 1}, EndReason: EndReasonCommandExited},
		{Type: ControlSize, Size: &Size{Width: 120, Height: 40}},
	}
	seen := map[ControlType]bool{}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, m := range msgs {
		seen[m.Type] = true
		if err := enc.Encode(m); err != nil {
			t.Fatal(err)
		}
	}
	for typ := range controlTypes {
		if !seen[typ] {
			t.Errorf("no sample of control type %q", typ)
		}
	}
	for i, line := range bytes.Split(bytes.TrimSpace(golden(t, "control.golden.jsonl", buf.Bytes())), []byte("\n")) {
		got, err := ParseControl(line)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, msgs[i]) {
			t.Errorf("line %d decoded %+v, want %+v", i, got, msgs[i])
		}
	}
}
