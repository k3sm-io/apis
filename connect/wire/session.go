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
	"encoding/json"
	"time"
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
// request and on the stream's status channel. They are untyped, so each is a
// metav1.StatusReason or a string as its use needs. The set is open.
const (
	// ReasonSessionEnded: the session is over, or another instance now has its
	// name.
	ReasonSessionEnded = "SessionEnded"
	// ReasonSeatHeld: the client does not hold the seat it needs.
	ReasonSeatHeld = "SeatHeld"
	// ReasonPresenceRequired: the session takes input only with a proof of user
	// presence, and there was none or the server cannot check one.
	ReasonPresenceRequired = "PresenceRequired"
	// ReasonResumeGap: some output between the requested offset and the oldest
	// one kept is gone.
	ReasonResumeGap = "ResumeGap"
	// ReasonPeerNotPermitted: the user of another cluster has no identity in this
	// one.
	ReasonPeerNotPermitted = "PeerNotPermitted"
	// ReasonLinkUnavailable: the node that runs the session cannot be reached
	// now. The session itself may be running.
	ReasonLinkUnavailable = "LinkUnavailable"
	// ReasonKindNotSupported: the server or the node does not know the session's
	// kind.
	ReasonKindNotSupported = "KindNotSupported"
	// ReasonKindNotPermitted: the user may not use sessions of this kind.
	ReasonKindNotPermitted = "KindNotPermitted"
)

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
	FinishedAt Time `json:"finishedAt"`
}

// Time is a time whose JSON is that of the Kubernetes metav1.Time: RFC 3339 in
// UTC with whole seconds, and null for the zero time.
type Time struct {
	time.Time
}

// MarshalJSON encodes t.
func (t Time) MarshalJSON() ([]byte, error) {
	if t.IsZero() {
		return []byte("null"), nil
	}
	return []byte(t.UTC().Format(`"` + time.RFC3339 + `"`)), nil
}

// UnmarshalJSON decodes b to local time.
func (t *Time) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		t.Time = time.Time{}
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return err
	}
	t.Time = v.Local()
	return nil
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
