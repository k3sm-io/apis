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
	"k8s.io/apimachinery/pkg/types"
)

// Resource names of the group, as they appear in REST paths and RBAC rules.
const (
	// ResourcePodSessions is the PodSession resource, namespaced.
	ResourcePodSessions = "podsessions"
	// ResourceConnectionKinds is the ConnectionKind resource, cluster scoped and
	// read only.
	ResourceConnectionKinds = "connectionkinds"
	// SubresourceAttach is the connect subresource of podsessions, and the right
	// to attach and receive.
	SubresourceAttach = "attach"
	// SubresourceInput is the right to send data toward the pod and to take a
	// seat. It is only checked, never served: a client that may send asks for it
	// with PodSessionAttachOptions.Input.
	SubresourceInput = "input"
)

// PodSessionPhase is a session's place in its life. The set is open.
type PodSessionPhase string

const (
	// PodSessionRunning means the session is running.
	PodSessionRunning PodSessionPhase = "Running"
	// PodSessionEnded means the session is over. The object stays until its exit
	// limit passes.
	PodSessionEnded PodSessionPhase = "Ended"
)

// SessionEndReason is why a session ended. The set is open.
type SessionEndReason string

const (
	// EndReasonCommandExited: the session's own command exited.
	EndReasonCommandExited SessionEndReason = "CommandExited"
	// EndReasonContainerExited: the container exited.
	EndReasonContainerExited SessionEndReason = "ContainerExited"
	// EndReasonOOMKilled: the pod was killed for its memory use.
	EndReasonOOMKilled SessionEndReason = "OOMKilled"
	// EndReasonDeleted: the session or its pod was deleted.
	EndReasonDeleted SessionEndReason = "Deleted"
	// EndReasonIdleTimeout: no client was attached for the session's IdleTTL.
	EndReasonIdleTimeout SessionEndReason = "IdleTimeout"
	// EndReasonShimLost: the process that held the session is gone. The object is
	// gone with it, so only the node's log carries this reason.
	EndReasonShimLost SessionEndReason = "ShimLost"
	// EndReasonDaemonReplaced: another build of the node's runtime daemon took
	// over. Only the node's log carries this reason.
	EndReasonDaemonReplaced SessionEndReason = "DaemonReplaced"
)

// Reasons a server of this group puts in metav1.Status.Reason, on a refused
// request and on the stream's status channel. The set is open.
const (
	// ReasonSessionEnded: the session is over, or another instance now has its
	// name.
	ReasonSessionEnded metav1.StatusReason = "SessionEnded"
	// ReasonSeatHeld: the client does not hold the seat it needs.
	ReasonSeatHeld metav1.StatusReason = "SeatHeld"
	// ReasonPresenceRequired: the session takes input only with a proof of user
	// presence, and there was none or the server cannot check one.
	ReasonPresenceRequired metav1.StatusReason = "PresenceRequired"
	// ReasonResumeGap: some output between the requested offset and the oldest
	// one kept is gone.
	ReasonResumeGap metav1.StatusReason = "ResumeGap"
	// ReasonPeerNotPermitted: the user of another cluster has no identity in this
	// one.
	ReasonPeerNotPermitted metav1.StatusReason = "PeerNotPermitted"
	// ReasonLinkUnavailable: the node that runs the session cannot be reached
	// now. The session itself may be running.
	ReasonLinkUnavailable metav1.StatusReason = "LinkUnavailable"
	// ReasonKindNotSupported: the server or the node does not know the session's
	// kind.
	ReasonKindNotSupported metav1.StatusReason = "KindNotSupported"
	// ReasonKindNotPermitted: the user may not use sessions of this kind.
	ReasonKindNotPermitted metav1.StatusReason = "KindNotPermitted"
)

// PodSession is a session kept in a container of a pod. Its metadata.name is
// what SessionName makes of its pod, its container and its own name.
type PodSession struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   PodSessionSpec   `json:"spec"`
	Status PodSessionStatus `json:"status,omitempty"`
}

// PodSessionSpec is what to run and how long to keep it. It does not change
// after create. Of the members named after a kind, exactly the one that matches
// Kind is set.
type PodSessionSpec struct {
	// Kind is the session's kind, the name of a ConnectionKind. Required.
	Kind string `json:"kind"`

	// PodName names the pod, in the session's own namespace.
	PodName string `json:"podName"`

	// Container names the container that holds the session. A kind whose target is
	// the whole pod may ignore it in its stream.
	Container string `json:"container"`

	// IdleTTL ends the session once no client has been attached for this long.
	// Unset means DefaultIdleTTL; the most is MaxIdleTTL.
	IdleTTL *metav1.Duration `json:"idleTTL,omitempty"`

	// PresenceRequired takes data toward the pod only from a client that has just
	// proved a person is present at its device. A server that does not enforce
	// that must refuse to create the session, with ReasonPresenceRequired.
	PresenceRequired bool `json:"presenceRequired,omitempty"`

	// ReplayBytes bounds the output kept for a client that attaches later. The
	// oldest output is dropped first. Unset means DefaultReplayBytes; the most is
	// MaxReplayBytes. A kind with no replay refuses a value other than zero.
	ReplayBytes *int64 `json:"replayBytes,omitempty"`

	// Terminal is set for KindTerminal.
	Terminal *TerminalSpec `json:"terminal,omitempty"`
}

// TerminalSpec is the terminal kind's part of a spec.
type TerminalSpec struct {
	// Command is the program and its arguments. It is not run in a shell. It has
	// at most MaxCommandArgs elements of at most MaxCommandBytes in total.
	//
	// Anyone who can get or list sessions reads it, so it must carry no secret,
	// and no component logs it.
	Command []string `json:"command"`

	// Columns and Rows are the terminal's first size. Unset means DefaultColumns
	// and DefaultRows.
	Columns int32 `json:"columns,omitempty"`
	Rows    int32 `json:"rows,omitempty"`
}

// PodSessionStatus is what the node reports.
type PodSessionStatus struct {
	// Phase summarizes the session's place in its life.
	Phase PodSessionPhase `json:"phase,omitempty"`

	// NodeName is the node that runs the session.
	NodeName string `json:"nodeName,omitempty"`

	// OpenedBy is who created the session. The server sets it from the request's
	// authenticated user and never reads it from the request.
	OpenedBy *SessionSubject `json:"openedBy,omitempty"`

	// Attachments is the number of attached clients.
	Attachments int32 `json:"attachments"`

	// Seats is every seat the kind has, a free one without a holder.
	Seats []SessionSeat `json:"seats,omitempty"`

	// Exit is the exit status once the session has ended; unset for a kind with
	// none.
	Exit *SessionExit `json:"exit,omitempty"`

	// EndReason is why the session ended. It is set for every kind.
	EndReason SessionEndReason `json:"endReason,omitempty"`

	// LastAttachedAt is when a client was last attached; unset if none ever was.
	LastAttachedAt *metav1.Time `json:"lastAttachedAt,omitempty"`

	// ReplayBytesHeld is the output the replay buffer holds now.
	ReplayBytesHeld int64 `json:"replayBytesHeld"`

	// BytesDropped is the output the replay buffer has dropped.
	BytesDropped int64 `json:"bytesDropped"`

	// Gaps is how many gaps clients were told of.
	Gaps int64 `json:"gaps"`

	// FramesRefused is the input answered with a refusal, over the session's life.
	FramesRefused int64 `json:"framesRefused"`

	// FramesUnknown is the messages dropped because the reader did not know them,
	// over the session's life.
	FramesUnknown int64 `json:"framesUnknown"`

	// Terminal is set for KindTerminal.
	Terminal *TerminalStatus `json:"terminal,omitempty"`
}

// TerminalStatus is the terminal kind's part of a status.
type TerminalStatus struct {
	// Columns and Rows are the terminal's current size.
	Columns int32 `json:"columns,omitempty"`
	Rows    int32 `json:"rows,omitempty"`
}

// SessionSubject is an authenticated user. UID is carried when the
// authenticator supplied one and may be empty. Attachments are keyed on the pair
// (Username, UID) exactly as given, so an empty UID is a distinct, valid value.
type SessionSubject struct {
	Username string `json:"username"`
	UID      string `json:"uid,omitempty"`
}

// SessionSeat is a seat of a session and who holds it.
type SessionSeat struct {
	// Name is the seat's name, such as SeatWriter.
	Name string `json:"name"`

	// Holder is unset when the seat is free.
	Holder *SessionAttachment `json:"holder,omitempty"`
}

// SessionAttachment names an attached client.
type SessionAttachment struct {
	// Subject is the client's user, as the server authenticated it.
	Subject *SessionSubject `json:"subject,omitempty"`

	// AttachmentID is the client's PodSessionAttachOptions.AttachmentID. It names
	// an attachment only together with Subject.
	AttachmentID string `json:"attachmentID,omitempty"`

	// Label is the client's PodSessionAttachOptions.Label. Nothing verifies it.
	Label string `json:"label,omitempty"`
}

// SessionExit is the exit status of a session's command.
type SessionExit struct {
	// Code is the exit code; a command ended by a signal reports 128 plus the
	// signal's number.
	Code int32 `json:"code"`

	// FinishedAt is when the command exited.
	FinishedAt metav1.Time `json:"finishedAt"`
}

// PodSessionList is a list of PodSession.
type PodSessionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []PodSession `json:"items"`
}

// SeatClaim is what an attaching client does about a seat.
type SeatClaim string

const (
	// SeatClaimIfFree takes the seat when nobody holds it.
	SeatClaimIfFree SeatClaim = "IfFree"
	// SeatClaimTake takes the seat, from its holder if there is one.
	SeatClaimTake SeatClaim = "Take"
)

// PodSessionAttachOptions are the query parameters of the attach subresource.
// None names a user: the server knows the client's.
type PodSessionAttachOptions struct {
	metav1.TypeMeta `json:",inline"`

	// AttachmentID names the attachment. The client chooses it, at random, and
	// keeps it when it reconnects, so input sent twice is used once. Empty means
	// the server chooses, and the client cannot resume its input. It is at most
	// MaxAttachmentIDBytes of printable ASCII.
	AttachmentID string `json:"attachmentID,omitempty"`

	// Input asks for the right to send data toward the pod. Without it the client
	// only receives.
	Input bool `json:"input,omitempty"`

	// Label is a name for the client shown to the others, such as the window or
	// the device. It is at most MaxLabelBytes of printable ASCII.
	Label string `json:"label,omitempty"`

	// Seat is the name of the seat that SeatClaim is about.
	Seat string `json:"seat,omitempty"`

	// SeatClaim is what the client does about Seat on attach. Empty leaves it,
	// except that a reconnecting client keeps a seat it still holds. Any other
	// value needs Input and Seat.
	SeatClaim SeatClaim `json:"seatClaim,omitempty"`

	// SessionUID, when set, is the instance of the session the client means:
	// ReasonSessionEnded when the name is now another's. ResumeOffset needs it.
	SessionUID types.UID `json:"sessionUID,omitempty"`

	// ResumeOffset is the offset of the first output byte the client has not
	// seen. Unset replays all the output kept.
	ResumeOffset *int64 `json:"resumeOffset,omitempty"`
}

// DeepCopyInto copies the receiver into out.
func (in *PodSessionSpec) DeepCopyInto(out *PodSessionSpec) {
	*out = *in
	if in.IdleTTL != nil {
		v := *in.IdleTTL
		out.IdleTTL = &v
	}
	if in.ReplayBytes != nil {
		v := *in.ReplayBytes
		out.ReplayBytes = &v
	}
	if in.Terminal != nil {
		v := *in.Terminal
		if v.Command != nil {
			v.Command = append([]string{}, v.Command...)
		}
		out.Terminal = &v
	}
}

// DeepCopyInto copies the receiver into out.
func (in *SessionAttachment) DeepCopyInto(out *SessionAttachment) {
	*out = *in
	if in.Subject != nil {
		v := *in.Subject
		out.Subject = &v
	}
}

// DeepCopyInto copies the receiver into out.
func (in *SessionSeat) DeepCopyInto(out *SessionSeat) {
	*out = *in
	if in.Holder != nil {
		out.Holder = new(SessionAttachment)
		in.Holder.DeepCopyInto(out.Holder)
	}
}

// DeepCopyInto copies the receiver into out.
func (in *PodSessionStatus) DeepCopyInto(out *PodSessionStatus) {
	*out = *in
	if in.OpenedBy != nil {
		v := *in.OpenedBy
		out.OpenedBy = &v
	}
	if in.Seats != nil {
		out.Seats = make([]SessionSeat, len(in.Seats))
		for i := range in.Seats {
			in.Seats[i].DeepCopyInto(&out.Seats[i])
		}
	}
	if in.Exit != nil {
		v := *in.Exit
		out.Exit = &v
	}
	if in.LastAttachedAt != nil {
		out.LastAttachedAt = in.LastAttachedAt.DeepCopy()
	}
	if in.Terminal != nil {
		v := *in.Terminal
		out.Terminal = &v
	}
}

// DeepCopyInto copies the receiver into out.
func (in *PodSession) DeepCopyInto(out *PodSession) {
	*out = *in
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

// DeepCopy returns a deep copy of the session.
func (in *PodSession) DeepCopy() *PodSession {
	if in == nil {
		return nil
	}
	out := new(PodSession)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy as a runtime.Object.
func (in *PodSession) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into out.
func (in *PodSessionList) DeepCopyInto(out *PodSessionList) {
	*out = *in
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]PodSession, len(in.Items))
		for i := range in.Items {
			in.Items[i].DeepCopyInto(&out.Items[i])
		}
	}
}

// DeepCopy returns a deep copy of the list.
func (in *PodSessionList) DeepCopy() *PodSessionList {
	if in == nil {
		return nil
	}
	out := new(PodSessionList)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy as a runtime.Object.
func (in *PodSessionList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into out.
func (in *PodSessionAttachOptions) DeepCopyInto(out *PodSessionAttachOptions) {
	*out = *in
	if in.ResumeOffset != nil {
		v := *in.ResumeOffset
		out.ResumeOffset = &v
	}
}

// DeepCopy returns a deep copy of the options.
func (in *PodSessionAttachOptions) DeepCopy() *PodSessionAttachOptions {
	if in == nil {
		return nil
	}
	out := new(PodSessionAttachOptions)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject returns a deep copy as a runtime.Object.
func (in *PodSessionAttachOptions) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}
