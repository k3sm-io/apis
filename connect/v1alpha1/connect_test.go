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
	"k8s.io/apimachinery/pkg/util/validation"

	"k3sm.io/apis/connect/wire"
	runtimev1 "k3sm.io/apis/runtime/v1"
)

func ptr[T any](v T) *T { return &v }

func sampleAttachment() *wire.SessionAttachment {
	return &wire.SessionAttachment{Subject: &wire.SessionSubject{Username: "jane", UID: "u-9"}, AttachmentID: "a-1", Label: "laptop"}
}

// sampleSession has every field set to a non-zero value, so the golden and the
// deep-copy check cover every field. A field added to the types belongs here.
func sampleSession() *PodSession {
	at := metav1.NewTime(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	return &PodSession{
		TypeMeta:   metav1.TypeMeta{APIVersion: "connect.k3sm.io/v1alpha1", Kind: "PodSession"},
		ObjectMeta: metav1.ObjectMeta{Name: "web-0.app.shell", Namespace: "default", UID: "u-1", CreationTimestamp: at},
		Spec: PodSessionSpec{
			Kind:             wire.KindTerminal,
			PodName:          "web-0",
			Container:        "app",
			IdleTTL:          &metav1.Duration{Duration: time.Hour},
			PresenceRequired: true,
			ReplayBytes:      ptr(int64(wire.DefaultReplayBytes)),
			Terminal:         &TerminalSpec{Command: []string{"/bin/sh", "-l"}, Columns: 80, Rows: 24},
		},
		Status: PodSessionStatus{
			Phase:           PodSessionEnded,
			NodeName:        "node-1",
			OpenedBy:        &wire.SessionSubject{Username: "jane", UID: "u-9"},
			Attachments:     2,
			Seats:           []wire.SessionSeat{{Name: wire.SeatWriter, Holder: sampleAttachment()}},
			Exit:            &wire.SessionExit{Code: 130, FinishedAt: wire.Time{Time: at.Time}},
			EndReason:       wire.EndReasonCommandExited,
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
		AttachmentID: "a-1", Input: true, Label: "laptop", Seat: wire.SeatWriter, SeatClaim: SeatClaimIfFree,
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
// refuses at open and ignores on a read. Package wire covers the stream.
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
		if s.Spec.Kind != wire.KindTerminal || s.Spec.Terminal == nil || s.Name != "web-0.app.shell" {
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
		if !errors.Is(err, ErrKindNotSupported) || errors.Is(err, wire.ErrInvalidSession) {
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
			if !errors.Is(err, wire.ErrInvalidSession) || errors.Is(err, ErrKindNotSupported) {
				t.Errorf("%s: DecodeCreate = %v, want wire.ErrInvalidSession", name, err)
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
		if s := l.Items[1]; s.Spec.Kind != wire.KindTerminal || s.Spec.Terminal == nil || s.Status.Terminal == nil {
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
	k, ok := LookupKind(wire.KindTerminal)
	if !ok {
		t.Fatal("the terminal kind is missing")
	}
	k.Seats[0].Capacity = 9
	k.InputExpiry.Duration = 1
	k.Channels[0] = 9
	ConnectionKinds()[0].Name = "x"
	if again, ok := LookupKind(wire.KindTerminal); !ok || again.Seats[0].Capacity != 1 || again.InputExpiry.Duration != wire.TerminalInputExpiry || again.Channels[0] != 4 {
		t.Errorf("the table changed: %+v", again)
	}
}

// TestKindTable checks each row against the channel plan, the spec and the runtime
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
			if c != int32(wire.ChannelResize) && (c < 16 || c > 127) {
				t.Errorf("%s owns channel %d, outside 16 to 127", k.Name, c)
			}
			if o, ok := owner[c]; ok {
				t.Errorf("channel %d is owned by %s and %s", c, o, k.Name)
			}
			owner[c] = k.Name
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
		{"the most elements", args(wire.MaxCommandArgs), nil},

		{"another pod's name", named("web-1.app.shell"), wire.ErrInvalidSession},
		{"another container's name", named("web-0.db.shell"), wire.ErrInvalidSession},
		{"a name of another form", named("shell"), wire.ErrInvalidSession},
		{"spec twice", `{` + spec + `,` + spec + `}`, wire.ErrInvalidSession},
		{"spec twice, folded", `{` + spec + `,"Spec":{"podName":"db-0"}}`, wire.ErrInvalidSession},
		{"metadata twice", `{"metadata":{},"metaData":{"name":"x"},` + spec + `}`, wire.ErrInvalidSession},
		{"an unknown top-level field twice", `{"later":1,"later":2,` + spec + `}`, wire.ErrInvalidSession},
		{"kind twice", `{"spec":{"kind":"terminal",` + common + `,"terminal":{"command":["sh"]}}}`, wire.ErrInvalidSession},
		{"kind twice, folded", `{"spec":{"Kind":"later",` + common + `,"terminal":{"command":["sh"]}}}`, wire.ErrInvalidSession},
		{"podName twice, folded", `{"spec":{` + common + `,"PODNAME":"db-0","terminal":{"command":["sh"]}}}`, wire.ErrInvalidSession},
		// U+212A, the Kelvin sign, folds to k.
		{"kind twice, folded outside ASCII", `{"spec":{"\u212Aind":"later",` + common + `,"terminal":{"command":["sh"]}}}`, wire.ErrInvalidSession},
		{"no member for the kind", `{"spec":{` + common + `}}`, wire.ErrInvalidSession},
		{"a null member for the kind", `{"spec":{` + common + `,"terminal":null}}`, wire.ErrInvalidSession},
		{"another kind's member", `{"spec":{` + common + `,"terminal":{"command":["sh"]},"later":{}}}`, wire.ErrInvalidSession},
		{"too many elements", args(wire.MaxCommandArgs + 1), wire.ErrInvalidSession},
		{"no spec", `{}`, wire.ErrInvalidSession},
		{"a null spec", `{"spec":null}`, wire.ErrInvalidSession},
		{"not an object", `[]`, wire.ErrInvalidSession},
		{"cut short", `{` + spec, wire.ErrInvalidSession},
		{"a second object", `{` + spec + `}{}`, wire.ErrInvalidSession},
		{"empty", ``, wire.ErrInvalidSession},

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
		if err := checkMembers("later", map[string]bool{"later": true, wire.KindTerminal: false}); err != nil {
			t.Error(err)
		}
		if err := checkMembers("later", map[string]bool{"later": true, wire.KindTerminal: true}); !errors.Is(err, wire.ErrInvalidSession) {
			t.Errorf("two members = %v, want wire.ErrInvalidSession", err)
		}
	})
}

// TestWireMatchesKubernetes checks what package wire writes itself, because it
// imports only the standard library, against the Kubernetes original.
func TestWireMatchesKubernetes(t *testing.T) {
	t.Parallel()
	if wire.MaxSessionNameLength != validation.DNS1123SubdomainMaxLength {
		t.Errorf("MaxSessionNameLength = %d, want %d", wire.MaxSessionNameLength, validation.DNS1123SubdomainMaxLength)
	}
	for _, name := range []string{
		"", "a", "a-1", "-a", "a-", "A", "a_b", "a b", "a\n", "caf\u00e9", "a.b", "a..b", ".a", "a.",
		strings.Repeat("a", 63), strings.Repeat("a", 64), strings.Repeat("A", 64), strings.Repeat("a", 253), strings.Repeat("a", 254),
	} {
		_, err := wire.SessionName("p", name, "s")
		sameVerdict(t, "label "+name, err, validation.IsDNS1123Label(name))
		if len(name) <= 63 { // longer ones may pass the limit of the whole
			_, err = wire.SessionName(name, "c", "s")
			sameVerdict(t, "subdomain "+name, err, validation.IsDNS1123Subdomain(name))
		}
	}
	_, err := wire.SessionName(strings.Repeat("a", 254), "c", "s")
	sameVerdict(t, "a long subdomain", err, validation.IsDNS1123Subdomain(strings.Repeat("a", 254)))

	for _, at := range []time.Time{
		{},
		time.Date(2026, 12, 22, 12, 0, 0, 999, time.UTC),
		time.Date(2026, 12, 22, 12, 0, 0, 0, time.FixedZone("", 3600)),
	} {
		got, gotErr := json.Marshal(wire.Time{Time: at})
		want, wantErr := json.Marshal(metav1.NewTime(at))
		if gotErr != nil || wantErr != nil || !bytes.Equal(got, want) {
			t.Errorf("%v encodes to %s, %v, want %s, %v", at, got, gotErr, want, wantErr)
		}
	}
	for _, in := range []string{`null`, `"2026-12-22T12:00:00Z"`, `"2026-12-22T12:00:00.5+01:00"`, `""`, `"x"`, `1`, `{}`} {
		var got wire.Time
		var want metav1.Time
		gotErr, wantErr := json.Unmarshal([]byte(in), &got), json.Unmarshal([]byte(in), &want)
		if (gotErr == nil) != (wantErr == nil) || !reflect.DeepEqual(got.Time, want.Time) {
			t.Errorf("%s decodes to %v, %v, want %v, %v", in, got, gotErr, want, wantErr)
		}
	}
}

// sameVerdict checks that err refuses what Kubernetes refuses, with its first
// message.
func sameVerdict(t *testing.T, what string, err error, msgs []string) {
	t.Helper()
	if (err == nil) != (len(msgs) == 0) || (err != nil && !strings.HasSuffix(err.Error(), msgs[0])) {
		t.Errorf("%q: %v, want %q", what, err, msgs)
	}
}
