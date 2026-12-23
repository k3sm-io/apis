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

package terminalv1alpha1

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func ptr[T any](v T) *T { return &v }

// sampleSession has every field set to a non-zero value, so the golden and the
// deep-copy check cover every field. A field added to the types belongs here.
func sampleSession() *TerminalSession {
	at := metav1.NewTime(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	return &TerminalSession{
		TypeMeta:   metav1.TypeMeta{APIVersion: "terminal.k3sm.io/v1alpha1", Kind: "TerminalSession"},
		ObjectMeta: metav1.ObjectMeta{Name: "shell", Namespace: "default", UID: "u-1", CreationTimestamp: at},
		Spec: TerminalSessionSpec{
			PodName:          "web-0",
			Container:        "app",
			Command:          []string{"/bin/sh", "-l"},
			ScrollbackBytes:  ptr(int64(DefaultScrollbackBytes)),
			IdleTTL:          &metav1.Duration{Duration: time.Hour},
			PresenceRequired: true,
		},
		Status: TerminalSessionStatus{
			Phase:      TerminalSessionEnded,
			NodeName:   "node-1",
			Writer:     &TerminalViewer{AttachmentID: "a-1", Subject: "jane", Label: "laptop"},
			Viewers:    2,
			ExitCode:   ptr(int32(130)),
			FinishedAt: &at,
		},
	}
}

func sampleOptions() *TerminalAttachOptions {
	return &TerminalAttachOptions{
		TypeMeta:     metav1.TypeMeta{APIVersion: "terminal.k3sm.io/v1alpha1", Kind: "TerminalAttachOptions"},
		AttachmentID: "a-1", Input: true, Label: "laptop", WriterClaim: WriterClaimIfFree, SessionUID: "u-1",
		ResumeOffset: ptr(int64(4096)), Columns: 120, Rows: 40,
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
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s changed; UPDATE_GOLDEN=1 accepts it\ngot:\n%s\nwant:\n%s", path, got, want)
	}
	return want
}

func TestScheme(t *testing.T) {
	t.Parallel()
	s := runtime.NewScheme()
	if err := AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	for kind, obj := range map[string]runtime.Object{
		"TerminalSession":       &TerminalSession{},
		"TerminalSessionList":   &TerminalSessionList{},
		"TerminalAttachOptions": &TerminalAttachOptions{},
	} {
		gvks, _, err := s.ObjectKinds(obj)
		want := schema.GroupVersionKind{Group: "terminal.k3sm.io", Version: "v1alpha1", Kind: kind}
		if err != nil || len(gvks) != 1 || gvks[0] != want {
			t.Errorf("%s registered as %v (%v), want %v", kind, gvks, err, want)
		}
	}
	if got := Resource(ResourceTerminalSessions).String(); got != "terminalsessions.terminal.k3sm.io" {
		t.Errorf("Resource = %q", got)
	}
}

// TestObjectsRoundTrip pins the JSON of every type and decodes it back.
func TestObjectsRoundTrip(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		file string
		in   runtime.Object
		out  runtime.Object
	}{
		{"terminalsession.golden.json", sampleSession(), &TerminalSession{}},
		{"terminalattachoptions.golden.json", sampleOptions(), &TerminalAttachOptions{}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			got, err := json.MarshalIndent(tc.in, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(golden(t, tc.file, append(got, '\n')), tc.out); err != nil {
				t.Fatal(err)
			}
			// A decoded time is the same instant in the local zone.
			want, have := tc.in, tc.out
			if s, ok := have.(*TerminalSession); ok {
				s.CreationTimestamp = metav1.NewTime(s.CreationTimestamp.UTC())
				s.Status.FinishedAt = ptr(metav1.NewTime(s.Status.FinishedAt.UTC()))
			}
			if !reflect.DeepEqual(have, want) {
				t.Errorf("round trip:\ngot  %+v\nwant %+v", have, want)
			}
		})
	}
}

func TestDeepCopyIsIndependent(t *testing.T) {
	t.Parallel()
	list := &TerminalSessionList{Items: []TerminalSession{*sampleSession()}}
	c := list.DeepCopyObject().(*TerminalSessionList)
	if !reflect.DeepEqual(c, list) {
		t.Fatal("the copy differs")
	}
	c.Items[0].Spec.Command[0] = "x"
	*c.Items[0].Spec.ScrollbackBytes = 1
	c.Items[0].Spec.IdleTTL.Duration = 1
	c.Items[0].Status.Writer.Subject = "x"
	*c.Items[0].Status.ExitCode = 1
	c.Items[0].Status.FinishedAt.Time = time.Time{}
	if !reflect.DeepEqual(&list.Items[0], sampleSession()) {
		t.Error("changing the copy changed the original")
	}
	o := sampleOptions()
	*o.DeepCopy().ResumeOffset = 1
	if !reflect.DeepEqual(o, sampleOptions()) {
		t.Error("changing the copied options changed the original")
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
	if Subprotocol != "v1.terminal.k3sm.io" {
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
	// The largest input fits the largest frame, and an age past the field is
	// capped rather than wrapped.
	b, err := InputFrame{Sequence: 1, Age: 1000 * time.Hour * 24, Data: make([]byte, MaxInputBytes)}.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ParseFrame(Frame(ChannelInput, b)); err != nil {
		t.Error(err)
	}
	if err := f.UnmarshalBinary(b); err != nil || f.Age < MaxInputAge {
		t.Errorf("capped age = %v, %v", f.Age, err)
	}
}

// TestControlRoundTrip pins each control message's JSON, one per line.
func TestControlRoundTrip(t *testing.T) {
	t.Parallel()
	msgs := []Control{
		{Type: ControlCursor, SessionUID: "u-1", Offset: 4096, Sequence: 7},
		{Type: ControlGap, Offset: 4096, NextOffset: 8192},
		{Type: ControlWriter, Writer: &TerminalViewer{AttachmentID: "a-1", Subject: "jane", Label: "laptop"}},
		{Type: ControlWriter},
		{Type: ControlViewers, Viewers: []TerminalViewer{{AttachmentID: "a-1", Subject: "jane"}, {AttachmentID: "a-2"}}},
		{Type: ControlTakeWriter},
		{Type: ControlReleaseWriter},
		{Type: ControlSize, Size: &Size{Width: 120, Height: 40}},
		{Type: ControlAck, Sequence: 8},
		{Type: ControlRefused, Sequence: 9, Reason: string(ReasonWriterHeld)},
		{Type: ControlRefused, Sequence: 10, Reason: ReasonInputTooOld},
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, m := range msgs {
		if err := enc.Encode(m); err != nil {
			t.Fatal(err)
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

// TestReadersSkipWhatTheyDoNotKnow is the one-release-apart rule: this reader
// takes the messages of the next release (a new channel, a new control type, new
// fields) and of the previous one (fields absent).
func TestReadersSkipWhatTheyDoNotKnow(t *testing.T) {
	t.Parallel()
	if ch, p, err := ParseFrame([]byte{9, 'x'}); err != nil || ch != 9 || string(p) != "x" {
		t.Errorf("a new channel = %d %q %v, want it returned to be skipped", ch, p, err)
	}
	if c, err := ParseControl([]byte(`{"type":"later","offset":3,"new":{"a":1}}`)); err != nil || c.Type != "later" || c.Offset != 3 {
		t.Errorf("a new control message = %+v, %v", c, err)
	}
	if c, err := ParseControl([]byte(`{"type":"cursor"}`)); err != nil || c.Type != ControlCursor {
		t.Errorf("an older cursor = %+v, %v", c, err)
	}
	var s TerminalSession
	next := `{"spec":{"podName":"web-0","command":["sh"],"new":true},"status":{"phase":"Later","viewers":1,"new":{}}}`
	if err := json.Unmarshal([]byte(next), &s); err != nil || s.Spec.PodName != "web-0" || s.Status.Phase != "Later" {
		t.Errorf("a newer object = %+v, %v", s, err)
	}
}
