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
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Subprotocol is the WebSocket subprotocol of the attach stream. A server refuses
// a handshake that does not offer it.
const Subprotocol = "v1.connect.k3sm.io"

// Channel is the first byte of every message: what the rest of it is.
//
// Channels 0 to 15 are common to all kinds, except 4, which the terminal kind
// owns. Channel 2 is standard error in the exec protocol and is never used here; 6
// to 15 are reserved. 16 to 127 are for channels that one kind owns, and none is
// assigned yet. 128 to 255 are reserved, and 255 is never assigned.
type Channel byte

const (
	// ChannelInput carries an InputFrame, client to server: data toward the pod.
	ChannelInput Channel = 0
	// ChannelOutput carries raw bytes, server to client: data from the pod.
	ChannelOutput Channel = 1
	// ChannelStatus carries one metav1.Status as JSON, server to client, and
	// ends the stream. A command's exit is the exec protocol's form: Success for
	// 0, otherwise the reason NonZeroExitCode with an ExitCode cause.
	ChannelStatus Channel = 3
	// ChannelResize carries a Size as JSON, client to server. It is the terminal
	// kind's. A client sends its size as its first message; the writer's sets the
	// terminal's.
	ChannelResize Channel = 4
	// ChannelControl carries a Control as JSON, both ways.
	ChannelControl Channel = 5
)

// Errors that end a stream.
var (
	// ErrMalformedFrame reports a message that does not follow the protocol.
	ErrMalformedFrame = errors.New("connect: malformed frame")
	// ErrForeignChannel reports a message on a channel that another kind owns.
	ErrForeignChannel = errors.New("connect: channel of another kind")
	// ErrWrongDirection reports a message that only the reader's own end sends, such
	// as output from a client.
	ErrWrongDirection = errors.New("connect: message in the wrong direction")
	// ErrTooManyUnknownFrames reports more than MaxUnknownFrames messages that the
	// reader does not know.
	ErrTooManyUnknownFrames = errors.New("connect: too many unknown frames")
)

// Frame returns the message that carries payload on ch.
func Frame(ch Channel, payload []byte) []byte {
	return append(append(make([]byte, 0, 1+len(payload)), byte(ch)), payload...)
}

// ParseFrame splits a message into its channel and payload, which aliases msg. A
// channel this package does not name is returned, not refused; Receiver also sorts
// those out.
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
	// session uses each number once.
	Sequence uint64
	// Age is how long ago the data was produced, by the client's own clock. It is
	// 0 and unread for a kind with no input expiry. It does not protect against a
	// repeat; Sequence does.
	Age time.Duration
	// Data goes toward the pod.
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

// ControlType says what a Control message means. The set is open: a reader drops
// a type it does not know.
type ControlType string

// Control types common to all kinds.
const (
	// ControlAttached is the first message a server sends: SessionUID is the
	// session's instance, Kind its kind and Seats its seats.
	ControlAttached ControlType = "attached"
	// ControlCursor, server to client: Offset is where the output that follows
	// starts, and Sequence the last input handled for this attachment.
	ControlCursor ControlType = "cursor"
	// ControlGap, server to client: output from Offset to NextOffset will not be
	// sent. Output continues at NextOffset.
	ControlGap ControlType = "gap"
	// ControlAttachments, server to client: Attachments is everyone attached, the
	// reader included. Sent on attach and to every client on every change.
	ControlAttachments ControlType = "attachments"
	// ControlAck, server to client: every input message up to Sequence has been
	// handled. It counts messages, not bytes.
	ControlAck ControlType = "ack"
	// ControlRefused, server to client: the input numbered Sequence was not used,
	// for Reason. Sequence 0 refuses a takeSeat, whose seat Name gives, or a
	// closeInput, with no Name.
	ControlRefused ControlType = "refused"
	// ControlSeat, server to client: Holder holds the seat Name; unset, it is
	// free. Sent to every client on every change.
	ControlSeat ControlType = "seat"
	// ControlTakeSeat, client to server, takes the seat Name, from its holder if
	// there is one.
	ControlTakeSeat ControlType = "takeSeat"
	// ControlReleaseSeat, client to server, gives the seat Name up.
	ControlReleaseSeat ControlType = "releaseSeat"
	// ControlCloseInput, client to server: no more data follows from this
	// attachment. Data from the pod goes on. A kind whose input cannot be closed
	// answers refused.
	ControlCloseInput ControlType = "closeInput"
	// ControlPresence is set aside for the proof of user presence. It has no
	// fields yet; both sides skip it.
	ControlPresence ControlType = "presence"
	// ControlExit, server to client: the session has ended, after all of its
	// output. EndReason says why, and Exit is set for a kind with an exit status.
	ControlExit ControlType = "exit"
)

// Control types of the terminal kind.
const (
	// ControlSize, server to client: Size is the terminal's size. Sent on attach
	// and to every client on every change.
	ControlSize ControlType = "size"
)

// Direction is which way a message goes on a stream.
type Direction byte

const (
	// ToServer is from the client to the server.
	ToServer Direction = 1
	// ToClient is from the server to the client.
	ToClient Direction = 2
)

// channelDirections is the ways each channel's messages go. A channel that a kind
// owns belongs here too: without a row, its messages are refused.
var channelDirections = map[Channel]Direction{
	ChannelInput:   ToServer,
	ChannelOutput:  ToClient,
	ChannelStatus:  ToClient,
	ChannelResize:  ToServer,
	ChannelControl: ToServer | ToClient,
}

// controlRule is the kind that owns a control type, "" for a common one, and the
// ways it goes.
type controlRule struct {
	kind string
	ways Direction
}

// controlTypes is every control type this version knows.
var controlTypes = map[ControlType]controlRule{
	ControlAttached:    {"", ToClient},
	ControlCursor:      {"", ToClient},
	ControlGap:         {"", ToClient},
	ControlAttachments: {"", ToClient},
	ControlAck:         {"", ToClient},
	ControlRefused:     {"", ToClient},
	ControlSeat:        {"", ToClient},
	ControlTakeSeat:    {"", ToServer},
	ControlReleaseSeat: {"", ToServer},
	ControlCloseInput:  {"", ToServer},
	ControlPresence:    {"", ToServer | ToClient},
	ControlExit:        {"", ToClient},
	ControlSize:        {KindTerminal, ToClient},
}

// ReasonInputTooOld is a Control.Reason beside the status reasons: the input
// passed the kind's input expiry before it could be used. The other refusals use
// ReasonSeatHeld and ReasonSessionEnded, and of the metav1 reasons Forbidden for
// an attachment without the input right, TooManyRequests for a limit, and
// MethodNotAllowed for what the kind does not take.
const ReasonInputTooOld = "InputTooOld"

// Control is the payload of ChannelControl. Type says which fields are set.
type Control struct {
	Type        ControlType         `json:"type"`
	SessionUID  string              `json:"sessionUID,omitempty"`
	Kind        string              `json:"kind,omitempty"`
	Seats       []SessionSeat       `json:"seats,omitempty"`
	Offset      uint64              `json:"offset,omitempty"`
	NextOffset  uint64              `json:"nextOffset,omitempty"`
	Sequence    uint64              `json:"sequence,omitempty"`
	Name        string              `json:"name,omitempty"`
	Holder      *SessionAttachment  `json:"holder,omitempty"`
	Attachments []SessionAttachment `json:"attachments,omitempty"`
	Reason      string              `json:"reason,omitempty"`
	Exit        *SessionExit        `json:"exit,omitempty"`
	EndReason   SessionEndReason    `json:"endReason,omitempty"`
	Size        *Size               `json:"size,omitempty"`
}

// ParseControl decodes a ChannelControl payload. Unknown fields are ignored. Of a
// type this version does not know only Type is returned: a later version may give
// the other fields another shape.
func ParseControl(payload []byte) (Control, error) {
	typ, err := controlType(payload)
	if err != nil {
		return Control{}, err
	}
	if _, ok := controlTypes[typ]; !ok {
		return Control{Type: typ}, nil
	}
	var c Control
	if err := json.Unmarshal(payload, &c); err != nil {
		return Control{}, fmt.Errorf("%w: control: %w", ErrMalformedFrame, err)
	}
	return c, nil
}

// controlType decodes the type of a ChannelControl payload and nothing else of it.
func controlType(payload []byte) (ControlType, error) {
	var head struct {
		Type ControlType `json:"type"`
	}
	if err := json.Unmarshal(payload, &head); err != nil {
		return "", fmt.Errorf("%w: control: %w", ErrMalformedFrame, err)
	}
	if head.Type == "" {
		return "", fmt.Errorf("%w: control without a type", ErrMalformedFrame)
	}
	return head.Type, nil
}

// Receiver sorts the messages that one end of an attachment reads into those to
// handle, those to drop and those that end the stream. Both ends of a stream use
// one. It is not safe for concurrent use.
type Receiver struct {
	kind    string
	way     Direction
	unknown int
}

// NewReceiver returns a Receiver for an attachment to a session of that kind. way
// is where the messages it reads go: a server passes ToServer and a client
// ToClient. With any other value it takes no message.
func NewReceiver(kind string, way Direction) *Receiver {
	return &Receiver{kind: kind, way: way}
}

// Receive splits a message into its channel and payload, which aliases msg. When
// known is false this version does not know the message's channel or its control
// type: it is counted, and the caller drops it. An error ends the stream; it is
// ErrMalformedFrame, ErrForeignChannel, ErrWrongDirection or
// ErrTooManyUnknownFrames.
func (r *Receiver) Receive(msg []byte) (ch Channel, payload []byte, known bool, err error) {
	ch, payload, err = ParseFrame(msg)
	if err != nil {
		return 0, nil, false, err
	}
	switch ch {
	case ChannelInput, ChannelOutput, ChannelStatus:
		known = true
	case ChannelControl:
		typ, err := controlType(payload)
		if err != nil {
			return 0, nil, false, err
		}
		rule, ok := controlTypes[typ]
		known = ok && (rule.kind == "" || rule.kind == r.kind)
		if known && !r.takes(rule.ways) {
			return 0, nil, false, fmt.Errorf("%w: control type %s", ErrWrongDirection, typ)
		}
	default:
		owner := channelKind(ch)
		if owner != "" && owner != r.kind {
			return 0, nil, false, fmt.Errorf("%w: channel %d is of kind %s, the session is of kind %s", ErrForeignChannel, ch, owner, r.kind)
		}
		known = owner != ""
	}
	if !known {
		r.unknown++
		if r.unknown > MaxUnknownFrames {
			return 0, nil, false, fmt.Errorf("%w: more than %d", ErrTooManyUnknownFrames, MaxUnknownFrames)
		}
		return ch, payload, false, nil
	}
	if !r.takes(channelDirections[ch]) {
		return 0, nil, false, fmt.Errorf("%w: channel %d", ErrWrongDirection, ch)
	}
	// What is left can only be malformed.
	switch ch {
	case ChannelInput:
		err = new(InputFrame).UnmarshalBinary(payload)
	case ChannelControl:
		_, err = ParseControl(payload)
	}
	if err != nil {
		return 0, nil, false, err
	}
	return ch, payload, true, nil
}

// takes reports whether a message that goes these ways may arrive here.
func (r *Receiver) takes(ways Direction) bool {
	return (r.way == ToServer || r.way == ToClient) && ways&r.way != 0
}

// Unknown returns how many messages were not known.
func (r *Receiver) Unknown() int {
	return r.unknown
}
