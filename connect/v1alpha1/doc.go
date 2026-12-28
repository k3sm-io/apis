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

// Package connectv1alpha1 holds the connect.k3sm.io/v1alpha1 API: the PodSession
// resource, a session kept in a pod while clients come and go, the ConnectionKind
// resource, what a kind of session is like, and the stream protocol a client
// speaks to a session.
//
// # The object
//
// A PodSession is namespaced and lives beside its pod. It has no storage of its
// own and no CustomResourceDefinition: a server of this group answers from the
// nodes, where the session lives, so an object exists exactly as long as the
// session does. A session ends with its command, its container or its idle limit,
// and its last output and exit code stay readable for a while after that.
//
// A session is addressed by namespace and name in the cluster whose API serves
// it, and its pod and node by name. Nothing here carries an IP address: one
// address can mean different machines on different networks. The object's name is
// made of its pod, its container and its own name (SessionName), so it is unique
// in the namespace and leads to the node without a lookup.
//
// It differs from `kubectl exec` and `kubectl attach` in what outlives what: an
// exec ends with its connection, while a session runs on with no client attached.
// A session survives a restart of the same build of the node's runtime daemon. A
// change of that build, up or down, ends it.
//
// # Kinds
//
// spec.kind says what the session is, and KindTerminal, a command on a terminal,
// is the only kind. What a kind needs and reports beyond the common fields is one
// member of spec and one of status, named after the kind; exactly the member that
// matches spec.kind is set. How a kind behaves is one row of a static table
// (ConnectionKinds). It is data: nothing registers into it.
//
// # Rights
//
// Two subresources name two rights, so a role grants them apart:
// podsessions/attach to attach and receive, and podsessions/input to send data
// toward the pod and take a seat.
//
// # The stream
//
// The attach subresource upgrades to a WebSocket with the subprotocol
// Subprotocol, and is refused when the client does not offer it. Every message is
// binary: one channel byte, then the payload (Frame). The channels common to all
// kinds are 0 input, 1 output, 3 status and 5 control; channel 4 is the terminal
// kind's resize. 0, 1, 3 and 4 match the numbers `kubectl exec` uses, but an input
// payload starts with a header here. See Channel for each payload and for who owns
// the other numbers.
//
// The first message a client gets is an attached control message, then a cursor
// with the offset its output starts at. Output offsets count the session's output
// bytes from 0, and each output byte advances the offset by one. A gap control
// message moves it: a client that falls behind loses output and is told how much,
// and never slows the session. A client that reconnects passes its offset
// (PodSessionAttachOptions.ResumeOffset) and continues where it stopped.
//
// A kind may have seats. The terminal kind has one, SeatWriter: the input of its
// holder is typed and its size is the terminal's. Input is numbered and
// acknowledged; input older than the kind's input expiry is refused, never used
// late. An attachment is its user and its attachment ID together, so the same ID
// under another user is another attachment.
//
// Receiver applies the rules for a message that a reader does not take. Each end
// reads through one and tells it which way its messages go, so a client's output,
// status or exit ends the stream instead of being believed.
//
// # Compatibility
//
// The API is alpha: until a release carries it, anything here may change. From
// that release on it grows by addition only. A field, a channel, a control type
// and a reason are never renumbered, renamed or used again, and a removed one
// stays reserved. A new kind is a new member of spec and status, a new member of
// the runtime contract's oneofs and a new row of the table, and nothing else.
//
// What a reader does with something it does not know depends on where it is:
//
//   - In a create, it is refused. spec.kind is read before anything else in the
//     spec, so an unknown kind is always answered with ReasonKindNotSupported, and
//     an unknown field in the spec of a known kind is refused after that
//     (DecodeCreate). A field given twice, a member of another kind, or a name
//     that does not match the spec is refused too, and a status is dropped.
//   - On an open stream, an unknown channel or control type is dropped and
//     counted, and the stream lives on up to MaxUnknownFrames.
//   - In an object that was read, it is ignored. A client never refuses an object
//     for a field or a kind it does not know, so it can list newer ones.
//
// Phases, reasons, end reasons and control types are open sets: treat an unknown
// value as the general case.
//
// The package builds pure Go and imports nothing from another k3sm.io module.
package connectv1alpha1
