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

package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func sampleAttachment() *SessionAttachment {
	return &SessionAttachment{Subject: &SessionSubject{Username: "jane", UID: "u-9"}, AttachmentID: "a-1", Label: "laptop"}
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

// TestImportsStdlibOnly keeps every other module out of the binaries that import
// this package, the rest of this module included.
func TestImportsStdlibOnly(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		checked++
		af, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range af.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if first, _, _ := strings.Cut(p, "/"); strings.Contains(first, ".") {
				t.Errorf("%s imports %s, which is outside the standard library", f, p)
			}
		}
	}
	if checked == 0 {
		t.Error("no file was checked")
	}
}

// TestKinds checks that each channel a kind owns has a direction, and that a
// caller cannot change the table through what it was given.
func TestKinds(t *testing.T) {
	t.Parallel()
	if _, ok := FindKind("later"); ok {
		t.Error("an unknown kind was found")
	}
	for _, k := range Kinds() {
		for _, c := range k.Channels {
			if channelDirections[c] == 0 {
				t.Errorf("channel %d of %s has no direction", c, k.Name)
			}
			if owner := channelKind(c); owner != k.Name {
				t.Errorf("channel %d is owned by %q, want %s", c, owner, k.Name)
			}
		}
	}
	k, ok := FindKind(KindTerminal)
	if !ok {
		t.Fatal("the terminal kind is missing")
	}
	k.Seats[0].Capacity = 9
	k.Channels[0] = 9
	Kinds()[0].Seats[0].Capacity = 9
	if again, ok := FindKind(KindTerminal); !ok || again.Seats[0].Capacity != 1 || again.Channels[0] != ChannelResize {
		t.Errorf("the table changed: %+v", again)
	}
}

// TestUnknownFramesAreDropped pins what a reader does with the messages of a later
// version: it drops and counts them, up to the limit.
func TestUnknownFramesAreDropped(t *testing.T) {
	t.Parallel()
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
	reasons := []string{
		ReasonSessionEnded, ReasonSeatHeld, ReasonPresenceRequired, ReasonResumeGap,
		ReasonPeerNotPermitted, ReasonLinkUnavailable, ReasonKindNotSupported, ReasonKindNotPermitted,
	}
	if want := []string{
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
		{Type: ControlRefused, Sequence: 9, Reason: ReasonSeatHeld},
		{Type: ControlRefused, Sequence: 10, Reason: ReasonInputTooOld},
		{Type: ControlRefused, Name: SeatWriter, Reason: "Forbidden"},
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
