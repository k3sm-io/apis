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
	"slices"
	"time"
)

// KindTerminal is the kind of a command on a terminal.
const KindTerminal = "terminal"

// SeatWriter is the terminal kind's one seat: its holder types, and its size is
// the terminal's.
const SeatWriter = "writer"

// Kind describes one kind of session.
type Kind struct {
	// Name is the kind's name, such as KindTerminal.
	Name string
	// Seats are the seats of a session of this kind.
	Seats []KindSeat
	// Replay is what a client that attaches later gets of earlier output.
	Replay ReplayMode
	// StreamShape says whether attachments share one stream.
	StreamShape StreamShape
	// InputExpiry is the age at which input is refused. Zero means that data is
	// never dropped for its age.
	InputExpiry time.Duration
	// InputClosable is whether an attachment may end its input while output goes
	// on (ControlCloseInput).
	InputClosable bool
	// ExitStatus is whether a session of this kind ends with an exit status.
	ExitStatus bool
	// UpstreamRight is the Kubernetes right on the target pod that allows the
	// same thing.
	UpstreamRight UpstreamRight
	// Channels are the stream channels this kind owns.
	Channels []Channel
}

// KindSeat is a seat that a kind declares.
type KindSeat struct {
	// Name is the seat's name.
	Name string `json:"name"`
	// Capacity is how many attachments hold it at once.
	Capacity int32 `json:"capacity"`
}

// ReplayMode is how a kind replays output. The set is open.
type ReplayMode string

const (
	// ReplayNone replays nothing.
	ReplayNone ReplayMode = "None"
	// ReplayByteRing replays the last output kept, addressed by byte offset, and
	// states what is missing as a gap.
	ReplayByteRing ReplayMode = "ByteRing"
)

// StreamShape is how the attachments of one session relate. The set is open.
type StreamShape string

const (
	// StreamShared means that every attachment sees one stream.
	StreamShared StreamShape = "Shared"
	// StreamPerAttachment means that each attachment is a stream of its own.
	StreamPerAttachment StreamShape = "PerAttachment"
)

// UpstreamRight is a right on a resource of the core API group.
type UpstreamRight struct {
	Verb        string `json:"verb"`
	Resource    string `json:"resource"`
	Subresource string `json:"subresource,omitempty"`
}

// kindTable is every kind this version knows. A new kind is a new row; a row's
// properties do not change once released.
var kindTable = []Kind{
	{
		Name:          KindTerminal,
		Seats:         []KindSeat{{Name: SeatWriter, Capacity: 1}},
		Replay:        ReplayByteRing,
		StreamShape:   StreamShared,
		InputExpiry:   TerminalInputExpiry,
		InputClosable: false,
		ExitStatus:    true,
		UpstreamRight: UpstreamRight{Verb: "create", Resource: "pods", Subresource: "exec"},
		Channels:      []Channel{ChannelResize},
	},
}

// Kinds returns every kind this version knows. The caller owns the result.
func Kinds() []Kind {
	out := make([]Kind, len(kindTable))
	for i, k := range kindTable {
		out[i] = k.clone()
	}
	return out
}

// FindKind returns the kind of that name, and false when this version does not
// know it. The caller owns the result.
func FindKind(name string) (Kind, bool) {
	for _, k := range kindTable {
		if k.Name == name {
			return k.clone(), true
		}
	}
	return Kind{}, false
}

// clone returns a copy of k that shares nothing with it.
func (k Kind) clone() Kind {
	k.Seats = slices.Clone(k.Seats)
	k.Channels = slices.Clone(k.Channels)
	return k
}

// channelKind returns the name of the kind that owns ch, or "" when none does.
func channelKind(ch Channel) string {
	for _, k := range kindTable {
		if slices.Contains(k.Channels, ch) {
			return k.Name
		}
	}
	return ""
}
