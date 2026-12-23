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
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
)

// Resource names of the group, as they appear in REST paths and RBAC rules.
const (
	// ResourceTerminalSessions is the resource itself.
	ResourceTerminalSessions = "terminalsessions"
	// SubresourceAttach is the connect subresource, and the right to watch.
	SubresourceAttach = "attach"
	// SubresourceInput is the right to type. It is only checked, never served: a
	// viewer that may type asks for it with TerminalAttachOptions.Input.
	SubresourceInput = "input"
)

// Session limits and defaults.
const (
	// DefaultScrollbackBytes is the output kept when the spec names no size.
	DefaultScrollbackBytes = 1 << 20
	// MaxScrollbackBytes is the most output a session may keep.
	MaxScrollbackBytes = 16 << 20
	// DefaultExitTTL is how long an ended session stays readable.
	DefaultExitTTL = 10 * time.Minute
	// DefaultColumns and DefaultRows are the terminal's size until a writer
	// sets one.
	DefaultColumns = 80
	DefaultRows    = 24
)

// TerminalSessionPhase is a session's place in its life. The set is open.
type TerminalSessionPhase string

const (
	// TerminalSessionRunning means the command is running.
	TerminalSessionRunning TerminalSessionPhase = "Running"
	// TerminalSessionEnded means the command has exited. The object stays until
	// its exit limit passes.
	TerminalSessionEnded TerminalSessionPhase = "Ended"
)

// Reasons a server of this group puts in metav1.Status.Reason, on a refused
// request and on the stream's status channel. The set is open.
const (
	// ReasonSessionEnded: the session is over, or another instance now has its
	// name.
	ReasonSessionEnded metav1.StatusReason = "SessionEnded"
	// ReasonWriterHeld: the viewer does not hold the writer seat.
	ReasonWriterHeld metav1.StatusReason = "WriterHeld"
	// ReasonPresenceRequired: the session takes input only with a proof of user
	// presence, and the viewer gave none.
	ReasonPresenceRequired metav1.StatusReason = "PresenceRequired"
	// ReasonResumeGap: some output between the requested offset and the oldest
	// one kept is gone.
	ReasonResumeGap metav1.StatusReason = "ResumeGap"
	// ReasonLinkUnavailable: the node that runs the session cannot be reached
	// now. The session itself may be running.
	ReasonLinkUnavailable metav1.StatusReason = "LinkUnavailable"
)

// TerminalSession is a terminal running in a container of a pod.
type TerminalSession struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TerminalSessionSpec   `json:"spec"`
	Status TerminalSessionStatus `json:"status,omitempty"`
}

// TerminalSessionSpec is what to run and how long to keep it. It does not change
// after create.
type TerminalSessionSpec struct {
	// PodName names the pod, in the session's own namespace.
	PodName string `json:"podName"`

	// Container names the container. It may be empty when the pod has one.
	Container string `json:"container,omitempty"`

	// Command is the program and its arguments. It is not run in a shell.
	Command []string `json:"command"`

	// ScrollbackBytes bounds the output kept for a viewer that attaches later.
	// The oldest output is dropped first. Unset means DefaultScrollbackBytes;
	// the most is MaxScrollbackBytes.
	ScrollbackBytes *int64 `json:"scrollbackBytes,omitempty"`

	// IdleTTL ends the session once no viewer has been attached for this long.
	// Unset means never.
	IdleTTL *metav1.Duration `json:"idleTTL,omitempty"`

	// PresenceRequired takes input only from a viewer that has just proved a
	// person is present at its device. A server that cannot check that must
	// refuse to create the session, with ReasonPresenceRequired.
	PresenceRequired bool `json:"presenceRequired,omitempty"`
}

// TerminalSessionStatus is what the node reports.
type TerminalSessionStatus struct {
	// Phase summarizes the session's place in its life.
	Phase TerminalSessionPhase `json:"phase,omitempty"`

	// NodeName is the node that runs the session.
	NodeName string `json:"nodeName,omitempty"`

	// Writer is the viewer that holds the writer seat; unset when it is free.
	Writer *TerminalViewer `json:"writer,omitempty"`

	// Viewers is the number of attached viewers, the writer included.
	Viewers int32 `json:"viewers"`

	// ExitCode is the command's exit code once it has exited; a command ended by
	// a signal reports 128 plus the signal's number.
	ExitCode *int32 `json:"exitCode,omitempty"`

	// FinishedAt is when the command exited.
	FinishedAt *metav1.Time `json:"finishedAt,omitempty"`
}

// TerminalViewer names an attached viewer.
type TerminalViewer struct {
	// AttachmentID is the viewer's TerminalAttachOptions.AttachmentID.
	AttachmentID string `json:"attachmentID,omitempty"`

	// Subject is the viewer's user name, as the server authenticated it.
	Subject string `json:"subject,omitempty"`

	// Label is the viewer's TerminalAttachOptions.Label. Nothing verifies it.
	Label string `json:"label,omitempty"`
}

// WriterClaim is what an attaching viewer does about the writer seat.
type WriterClaim string

const (
	// WriterClaimIfFree takes the seat when nobody holds it.
	WriterClaimIfFree WriterClaim = "IfFree"
	// WriterClaimTake takes the seat, from its holder if there is one.
	WriterClaimTake WriterClaim = "Take"
)

// TerminalSessionList is a list of TerminalSession.
type TerminalSessionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []TerminalSession `json:"items"`
}

// TerminalAttachOptions are the query parameters of the attach subresource.
type TerminalAttachOptions struct {
	metav1.TypeMeta `json:",inline"`

	// AttachmentID names the viewer. The client chooses it, at random, and keeps
	// it when it reconnects, so input sent twice is typed once. Empty means the
	// server chooses, and the viewer cannot resume its input.
	AttachmentID string `json:"attachmentID,omitempty"`

	// Input asks for the right to type. Without it the viewer only watches.
	Input bool `json:"input,omitempty"`

	// Label is a name for the viewer shown to the others, such as the window or
	// the device.
	Label string `json:"label,omitempty"`

	// WriterClaim is what the viewer does about the writer seat on attach. Empty
	// leaves it, except that a reconnecting viewer keeps a seat it still holds.
	// Any other value needs Input.
	WriterClaim WriterClaim `json:"writerClaim,omitempty"`

	// SessionUID, when set, is the instance of the session the viewer means:
	// ReasonSessionEnded when the name is now another's. ResumeOffset needs it.
	SessionUID types.UID `json:"sessionUID,omitempty"`

	// ResumeOffset is the offset of the first output byte the viewer has not
	// seen. Unset replays all the output kept.
	ResumeOffset *int64 `json:"resumeOffset,omitempty"`

	// Columns and Rows are the viewer's size; both or neither.
	Columns int32 `json:"columns,omitempty"`
	Rows    int32 `json:"rows,omitempty"`
}

// DeepCopyInto copies the receiver into out.
func (in *TerminalSessionSpec) DeepCopyInto(out *TerminalSessionSpec) {
	*out = *in
	if in.Command != nil {
		out.Command = append([]string{}, in.Command...)
	}
	if in.ScrollbackBytes != nil {
		v := *in.ScrollbackBytes
		out.ScrollbackBytes = &v
	}
	if in.IdleTTL != nil {
		v := *in.IdleTTL
		out.IdleTTL = &v
	}
}

// DeepCopyInto copies the receiver into out.
func (in *TerminalSessionStatus) DeepCopyInto(out *TerminalSessionStatus) {
	*out = *in
	if in.Writer != nil {
		v := *in.Writer
		out.Writer = &v
	}
	if in.ExitCode != nil {
		v := *in.ExitCode
		out.ExitCode = &v
	}
	if in.FinishedAt != nil {
		out.FinishedAt = in.FinishedAt.DeepCopy()
	}
}

// DeepCopyInto copies the receiver into out.
func (in *TerminalSession) DeepCopyInto(out *TerminalSession) {
	*out = *in
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

// DeepCopy returns a deep copy of the session.
func (in *TerminalSession) DeepCopy() *TerminalSession {
	if in == nil {
		return nil
	}
	out := new(TerminalSession)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy as a runtime.Object.
func (in *TerminalSession) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into out.
func (in *TerminalSessionList) DeepCopyInto(out *TerminalSessionList) {
	*out = *in
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]TerminalSession, len(in.Items))
		for i := range in.Items {
			in.Items[i].DeepCopyInto(&out.Items[i])
		}
	}
}

// DeepCopy returns a deep copy of the list.
func (in *TerminalSessionList) DeepCopy() *TerminalSessionList {
	if in == nil {
		return nil
	}
	out := new(TerminalSessionList)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy as a runtime.Object.
func (in *TerminalSessionList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into out.
func (in *TerminalAttachOptions) DeepCopyInto(out *TerminalAttachOptions) {
	*out = *in
	if in.ResumeOffset != nil {
		v := *in.ResumeOffset
		out.ResumeOffset = &v
	}
}

// DeepCopy returns a deep copy of the options.
func (in *TerminalAttachOptions) DeepCopy() *TerminalAttachOptions {
	if in == nil {
		return nil
	}
	out := new(TerminalAttachOptions)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy as a runtime.Object.
func (in *TerminalAttachOptions) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}
