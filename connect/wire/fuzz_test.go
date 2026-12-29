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
	"errors"
	"reflect"
	"testing"
	"time"
)

// FuzzReceive asserts that a message Receiver takes goes the reader's way, is
// within its limit and decodes, that one it does not know is counted, and that one
// it refuses yields nothing but an error of the package. Seeds live in
// testdata/fuzz/FuzzReceive.
func FuzzReceive(f *testing.F) {
	f.Add(true, []byte{})
	f.Add(true, Frame(ChannelControl, []byte(`{"type":"takeSeat","name":"writer"}`)))
	f.Add(false, Frame(ChannelOutput, []byte("$ ")))
	f.Fuzz(func(t *testing.T, toServer bool, msg []byte) {
		way := ToClient
		if toServer {
			way = ToServer
		}
		for _, kind := range []string{KindTerminal, "later"} {
			r := NewReceiver(kind, way)
			ch, payload, known, err := r.Receive(msg)
			if err != nil {
				if !errors.Is(err, ErrMalformedFrame) && !errors.Is(err, ErrForeignChannel) && !errors.Is(err, ErrWrongDirection) {
					t.Fatalf("%s: unexpected error %v", kind, err)
				}
				if ch != 0 || payload != nil || known || r.Unknown() != 0 {
					t.Fatalf("%s: refused with channel %d, payload %q, known %v, counted %d", kind, ch, payload, known, r.Unknown())
				}
				continue
			}
			if len(msg) == 0 || len(msg) > MaxFrameBytes || byte(ch) != msg[0] || !bytes.Equal(payload, msg[1:]) {
				t.Fatalf("%s: channel %d and %d bytes of a message of %d", kind, ch, len(payload), len(msg))
			}
			if !known {
				if r.Unknown() != 1 {
					t.Fatalf("%s: a dropped message counted %d", kind, r.Unknown())
				}
				continue
			}
			if r.Unknown() != 0 || channelDirections[ch]&way == 0 {
				t.Fatalf("%s: took channel %d toward %d, counted %d", kind, ch, way, r.Unknown())
			}
			switch ch {
			case ChannelInput:
				var in InputFrame
				if err := in.UnmarshalBinary(payload); err != nil || in.Sequence == 0 {
					t.Fatalf("%s: took input %+v, %v", kind, in, err)
				}
			case ChannelResize:
				if kind != KindTerminal {
					t.Fatalf("%s: took a resize", kind)
				}
			case ChannelControl:
				c, err := ParseControl(payload)
				rule, ok := controlTypes[c.Type]
				if err != nil || !ok || rule.ways&way == 0 || (rule.kind != "" && rule.kind != kind) {
					t.Fatalf("%s: took control %+v, %v", kind, c, err)
				}
			}
		}
	})
}

// FuzzInputFrame asserts that an input payload is refused without a change to the
// frame, or decodes to a frame that encodes to the same bytes. Seeds live in
// testdata/fuzz/FuzzInputFrame.
func FuzzInputFrame(f *testing.F) {
	f.Add([]byte{})
	f.Add(make([]byte, inputHeaderBytes))
	f.Add(append([]byte{0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 20}, "ls\r"...))
	f.Fuzz(func(t *testing.T, b []byte) {
		before := InputFrame{Sequence: 7, Age: time.Second, Data: []byte("x")}
		in := before
		if err := in.UnmarshalBinary(b); err != nil {
			if !errors.Is(err, ErrMalformedFrame) || !reflect.DeepEqual(in, before) {
				t.Fatalf("refused %x with %v and left %+v", b, err, in)
			}
			return
		}
		if in.Sequence == 0 || in.Age < 0 || len(in.Data) > MaxInputBytes {
			t.Fatalf("accepted %x as %+v", b, in)
		}
		if out, err := in.MarshalBinary(); err != nil || !bytes.Equal(out, b) {
			t.Fatalf("%x encodes to %x, %v", b, out, err)
		}
	})
}

// FuzzParseSessionName asserts that a name is refused with no part of it returned,
// or splits into parts that SessionName joins to the same name. Seeds live in
// testdata/fuzz/FuzzParseSessionName.
func FuzzParseSessionName(f *testing.F) {
	for _, s := range []string{"web-0.app.shell", "web.v1.example.app.shell", "", "app.shell", "web-0..shell"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		pod, container, session, err := ParseSessionName(name)
		if err != nil {
			if !errors.Is(err, ErrInvalidSession) || pod != "" || container != "" || session != "" {
				t.Fatalf("refused %q with %q, %q, %q, %v", name, pod, container, session, err)
			}
			return
		}
		if len(name) > MaxSessionNameLength {
			t.Fatalf("accepted a name of %d characters", len(name))
		}
		if again, err := SessionName(pod, container, session); err != nil || again != name {
			t.Fatalf("%q splits into parts that join to %q, %v", name, again, err)
		}
	})
}
