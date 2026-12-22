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
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Subprotocol is the WebSocket subprotocol of the attach stream.
const Subprotocol = "v1.terminal.k3sm.io"

// Stream limits.
const (
	// MaxInputBytes is the most data one input frame carries.
	MaxInputBytes = 32 << 10
	// MaxFrameBytes is the most a frame holds, its channel byte included. A
	// reader may close the stream on a longer one.
	MaxFrameBytes = 64 << 10
	// MaxInputAge is how old input may be when it reaches the terminal. A client
	// drops unacknowledged input at this age instead of sending it again, and the
	// session refuses what arrives or waits longer.
	MaxInputAge = 5 * time.Second
)

// Channel is the first byte of every message: what the rest of it is.
type Channel byte

const (
	// ChannelInput carries an InputFrame, client to server.
	ChannelInput Channel = 0
	// ChannelOutput carries raw output bytes, server to client.
	ChannelOutput Channel = 1
	// Channel 2 is standard error in the exec protocol. A terminal has one
	// output, so it is never used here.

	// ChannelStatus carries one metav1.Status as JSON, server to client, and
	// ends the stream. A command's exit is the exec protocol's form: Success for
	// 0, otherwise the reason NonZeroExitCode with an ExitCode cause.
	ChannelStatus Channel = 3
	// ChannelResize carries a Size as JSON, client to server. The writer's sets
	// the terminal's size.
	ChannelResize Channel = 4
	// ChannelControl carries a Control as JSON, both ways.
	ChannelControl Channel = 5
)

// ErrMalformedFrame reports a message that does not follow the protocol.
var ErrMalformedFrame = errors.New("terminal: malformed frame")

// Frame returns the message that carries payload on ch.
func Frame(ch Channel, payload []byte) []byte {
	return append(append(make([]byte, 0, 1+len(payload)), byte(ch)), payload...)
}

// ParseFrame splits a message into its channel and payload, which aliases msg. A
// channel this package does not name is returned, not refused: the caller skips
// it.
func ParseFrame(msg []byte) (Channel, []byte, error) {
	switch {
	case len(msg) == 0:
		return 0, nil, fmt.Errorf("%w: empty message", ErrMalformedFrame)
	case len(msg) > MaxFrameBytes:
		return 0, nil, fmt.Errorf("%w: %d bytes, the most is %d", ErrMalformedFrame, len(msg), MaxFrameBytes)
	}
	return Channel(msg[0]), msg[1:], nil
}

// InputFrame is the payload of ChannelInput: an 8-byte sequence number, a 4-byte
// age in milliseconds, both big-endian, then the data.
type InputFrame struct {
	// Sequence numbers one attachment's input frames, from 1, increasing. The
	// session types each number once.
	Sequence uint64
	// Age is how long ago the input was typed, by the client's own clock.
	Age time.Duration
	// Data is what was typed.
	Data []byte
}

// inputHeaderBytes is the length of an input payload's fixed part.
const inputHeaderBytes = 12

// MarshalBinary encodes f as a ChannelInput payload. An age is rounded down to a
// millisecond and capped at the field's largest value.
func (f InputFrame) MarshalBinary() ([]byte, error) {
	switch {
	case f.Sequence == 0:
		return nil, fmt.Errorf("%w: input sequence 0", ErrMalformedFrame)
	case len(f.Data) > MaxInputBytes:
		return nil, fmt.Errorf("%w: %d bytes of input, the most is %d", ErrMalformedFrame, len(f.Data), MaxInputBytes)
	}
	age := min(max(f.Age.Milliseconds(), 0), 1<<32-1)
	b := make([]byte, inputHeaderBytes, inputHeaderBytes+len(f.Data))
	binary.BigEndian.PutUint64(b, f.Sequence)
	binary.BigEndian.PutUint32(b[8:], uint32(age))
	return append(b, f.Data...), nil
}

// UnmarshalBinary decodes a ChannelInput payload. Data aliases b.
func (f *InputFrame) UnmarshalBinary(b []byte) error {
	switch {
	case len(b) < inputHeaderBytes:
		return fmt.Errorf("%w: input of %d bytes", ErrMalformedFrame, len(b))
	case len(b)-inputHeaderBytes > MaxInputBytes:
		return fmt.Errorf("%w: %d bytes of input, the most is %d", ErrMalformedFrame, len(b)-inputHeaderBytes, MaxInputBytes)
	}
	seq := binary.BigEndian.Uint64(b)
	if seq == 0 {
		return fmt.Errorf("%w: input sequence 0", ErrMalformedFrame)
	}
	f.Sequence = seq
	f.Age = time.Duration(binary.BigEndian.Uint32(b[8:])) * time.Millisecond
	f.Data = b[inputHeaderBytes:]
	return nil
}

// Size is the payload of ChannelResize. The field names are the exec protocol's.
type Size struct {
	Width  uint16 `json:"Width"`
	Height uint16 `json:"Height"`
}

// ControlType says what a Control message means. The set is open: skip a type
// you do not know.
type ControlType string

const (
	// ControlCursor is the first message a server sends: SessionUID is the
	// session's instance, Offset where the output that follows starts, and
	// Sequence the last input handled for this attachment.
	ControlCursor ControlType = "cursor"
	// ControlGap, server to client: output from Offset to NextOffset will not be
	// sent. Output continues at NextOffset.
	ControlGap ControlType = "gap"
	// ControlWriter, server to client: Writer holds the seat; unset, it is free.
	// Sent on attach and to every viewer on every change.
	ControlWriter ControlType = "writer"
	// ControlViewers, server to client: Viewers is everyone attached, the reader
	// included. Sent on attach and to every viewer on every change.
	ControlViewers ControlType = "viewers"
	// ControlTakeWriter, client to server, takes the seat, from its holder if
	// there is one.
	ControlTakeWriter ControlType = "takeWriter"
	// ControlReleaseWriter, client to server, gives the seat up.
	ControlReleaseWriter ControlType = "releaseWriter"
	// ControlSize, server to client: Size is the terminal's size. Sent on attach
	// and to every viewer on every change.
	ControlSize ControlType = "size"
	// ControlAck, server to client: every input up to Sequence has been handled.
	ControlAck ControlType = "ack"
	// ControlRefused, server to client: the input numbered Sequence was not
	// typed, for Reason. Sequence 0 refuses a takeWriter.
	ControlRefused ControlType = "refused"
	// ControlPresence is set aside for the proof of user presence. It has no
	// fields yet; both sides skip it.
	ControlPresence ControlType = "presence"
)

// ReasonInputTooOld is a Control.Reason beside the status reasons: the input
// passed MaxInputAge before it could be typed.
const ReasonInputTooOld = "InputTooOld"

// Control is the payload of ChannelControl. Type says which fields are set.
type Control struct {
	Type       ControlType      `json:"type"`
	SessionUID string           `json:"sessionUID,omitempty"`
	Offset     uint64           `json:"offset,omitempty"`
	NextOffset uint64           `json:"nextOffset,omitempty"`
	Sequence   uint64           `json:"sequence,omitempty"`
	Writer     *TerminalViewer  `json:"writer,omitempty"`
	Viewers    []TerminalViewer `json:"viewers,omitempty"`
	Size       *Size            `json:"size,omitempty"`
	Reason     string           `json:"reason,omitempty"`
}

// ParseControl decodes a ChannelControl payload. Unknown fields are ignored and
// an unknown type is returned as it is.
func ParseControl(payload []byte) (Control, error) {
	var c Control
	if err := json.Unmarshal(payload, &c); err != nil {
		return Control{}, fmt.Errorf("%w: control: %w", ErrMalformedFrame, err)
	}
	if c.Type == "" {
		return Control{}, fmt.Errorf("%w: control without a type", ErrMalformedFrame)
	}
	return c, nil
}
