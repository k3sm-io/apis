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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// KindTerminal is the PodSessionSpec.Kind of a command on a terminal.
const KindTerminal = "terminal"

// SeatWriter is the terminal kind's one seat: its holder types, and its size is
// the terminal's.
const SeatWriter = "writer"

// ConnectionKind describes one kind of session. Its metadata.name is the kind's
// name, the value of PodSessionSpec.Kind. It is cluster scoped and read only.
type ConnectionKind struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// Seats are the seats of a session of this kind.
	Seats []KindSeat `json:"seats,omitempty"`

	// Replay is what a client that attaches later gets of earlier output.
	Replay ReplayMode `json:"replay"`

	// StreamShape says whether attachments share one stream.
	StreamShape StreamShape `json:"streamShape"`

	// InputExpiry is the age at which input is refused. Unset means that data is
	// never dropped for its age.
	InputExpiry *metav1.Duration `json:"inputExpiry,omitempty"`

	// InputClosable is whether an attachment may end its input while output goes
	// on (ControlCloseInput).
	InputClosable bool `json:"inputClosable"`

	// ExitStatus is whether a session of this kind ends with an exit status.
	ExitStatus bool `json:"exitStatus"`

	// UpstreamRight is the Kubernetes right on the target pod that allows the
	// same thing. It is required beside this group's own rights.
	UpstreamRight UpstreamRight `json:"upstreamRight"`

	// Channels are the stream channels this kind owns.
	Channels []int32 `json:"channels,omitempty"`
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

// ConnectionKindList is a list of ConnectionKind.
type ConnectionKindList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []ConnectionKind `json:"items"`
}

// kindTable is every kind this version knows. A new kind is a new row; a row's
// properties do not change once released.
var kindTable = []ConnectionKind{
	{
		TypeMeta:      metav1.TypeMeta{APIVersion: GroupName + "/v1alpha1", Kind: "ConnectionKind"},
		ObjectMeta:    metav1.ObjectMeta{Name: KindTerminal},
		Seats:         []KindSeat{{Name: SeatWriter, Capacity: 1}},
		Replay:        ReplayByteRing,
		StreamShape:   StreamShared,
		InputExpiry:   &metav1.Duration{Duration: TerminalInputExpiry},
		InputClosable: false,
		ExitStatus:    true,
		UpstreamRight: UpstreamRight{Verb: "create", Resource: "pods", Subresource: "exec"},
		Channels:      []int32{int32(ChannelResize)},
	},
}

// ConnectionKinds returns every kind this version knows. The caller owns the
// result.
func ConnectionKinds() []ConnectionKind {
	l := ConnectionKindList{Items: kindTable}
	return l.DeepCopy().Items
}

// LookupKind returns the kind of that name, and false when this version does not
// know it. The caller owns the result.
func LookupKind(name string) (*ConnectionKind, bool) {
	for i := range kindTable {
		if kindTable[i].Name == name {
			return kindTable[i].DeepCopy(), true
		}
	}
	return nil, false
}

// channelKind returns the name of the kind that owns ch, or "" when none does.
func channelKind(ch Channel) string {
	for i := range kindTable {
		for _, c := range kindTable[i].Channels {
			if c == int32(ch) {
				return kindTable[i].Name
			}
		}
	}
	return ""
}

// DeepCopyInto copies the receiver into out.
func (in *ConnectionKind) DeepCopyInto(out *ConnectionKind) {
	*out = *in
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	if in.Seats != nil {
		out.Seats = append([]KindSeat{}, in.Seats...)
	}
	if in.InputExpiry != nil {
		v := *in.InputExpiry
		out.InputExpiry = &v
	}
	if in.Channels != nil {
		out.Channels = append([]int32{}, in.Channels...)
	}
}

// DeepCopy returns a deep copy of the kind.
func (in *ConnectionKind) DeepCopy() *ConnectionKind {
	if in == nil {
		return nil
	}
	out := new(ConnectionKind)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy as a runtime.Object.
func (in *ConnectionKind) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into out.
func (in *ConnectionKindList) DeepCopyInto(out *ConnectionKindList) {
	*out = *in
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]ConnectionKind, len(in.Items))
		for i := range in.Items {
			in.Items[i].DeepCopyInto(&out.Items[i])
		}
	}
}

// DeepCopy returns a deep copy of the list.
func (in *ConnectionKindList) DeepCopy() *ConnectionKindList {
	if in == nil {
		return nil
	}
	out := new(ConnectionKindList)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy as a runtime.Object.
func (in *ConnectionKindList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}
