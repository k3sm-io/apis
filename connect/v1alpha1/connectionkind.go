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

	"k3sm.io/apis/connect/wire"
)

// ConnectionKind describes one kind of session. Its metadata.name is the kind's
// name, the value of PodSessionSpec.Kind. It is cluster scoped and read only.
type ConnectionKind struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// Seats are the seats of a session of this kind.
	Seats []wire.KindSeat `json:"seats,omitempty"`

	// Replay is what a client that attaches later gets of earlier output.
	Replay wire.ReplayMode `json:"replay"`

	// StreamShape says whether attachments share one stream.
	StreamShape wire.StreamShape `json:"streamShape"`

	// InputExpiry is the age at which input is refused. Unset means that data is
	// never dropped for its age.
	InputExpiry *metav1.Duration `json:"inputExpiry,omitempty"`

	// InputClosable is whether an attachment may end its input while output goes
	// on (wire.ControlCloseInput).
	InputClosable bool `json:"inputClosable"`

	// ExitStatus is whether a session of this kind ends with an exit status.
	ExitStatus bool `json:"exitStatus"`

	// UpstreamRight is the Kubernetes right on the target pod that allows the
	// same thing. It is required beside this group's own rights.
	UpstreamRight wire.UpstreamRight `json:"upstreamRight"`

	// Channels are the stream channels this kind owns.
	Channels []int32 `json:"channels,omitempty"`
}

// ConnectionKindList is a list of ConnectionKind.
type ConnectionKindList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []ConnectionKind `json:"items"`
}

// ConnectionKinds returns every kind this version knows, built from wire.Kinds.
// The caller owns the result.
func ConnectionKinds() []ConnectionKind {
	kinds := wire.Kinds()
	out := make([]ConnectionKind, len(kinds))
	for i, k := range kinds {
		out[i] = connectionKind(k)
	}
	return out
}

// LookupKind returns the kind of that name, and false when this version does not
// know it. The caller owns the result.
func LookupKind(name string) (*ConnectionKind, bool) {
	k, ok := wire.FindKind(name)
	if !ok {
		return nil, false
	}
	out := connectionKind(k)
	return &out, true
}

// connectionKind returns k as an object. It shares k's seats.
func connectionKind(k wire.Kind) ConnectionKind {
	out := ConnectionKind{
		TypeMeta:      metav1.TypeMeta{APIVersion: SchemeGroupVersion.String(), Kind: "ConnectionKind"},
		ObjectMeta:    metav1.ObjectMeta{Name: k.Name},
		Seats:         k.Seats,
		Replay:        k.Replay,
		StreamShape:   k.StreamShape,
		InputClosable: k.InputClosable,
		ExitStatus:    k.ExitStatus,
		UpstreamRight: k.UpstreamRight,
	}
	if k.InputExpiry != 0 {
		out.InputExpiry = &metav1.Duration{Duration: k.InputExpiry}
	}
	for _, c := range k.Channels {
		out.Channels = append(out.Channels, int32(c))
	}
	return out
}

// DeepCopyInto copies the receiver into out.
func (in *ConnectionKind) DeepCopyInto(out *ConnectionKind) {
	*out = *in
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	if in.Seats != nil {
		out.Seats = append([]wire.KindSeat{}, in.Seats...)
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
