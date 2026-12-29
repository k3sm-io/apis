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

// Package wire holds the rules of a kept session that need no Kubernetes type: the
// stream protocol a client speaks to a session, the kinds of session, the limits,
// the reasons and the names. The objects of the API are in package
// k3sm.io/apis/connect/v1alpha1, which uses this one.
//
// The package imports only the standard library, and a test keeps it so. A node's
// runtime daemon and the shim of each container enforce these rules themselves,
// and neither carries the Kubernetes libraries.
//
// # The stream
//
// The attach subresource of a PodSession upgrades to a WebSocket with the
// subprotocol Subprotocol, and is refused when the client does not offer it. Every
// message is binary: one channel byte, then the payload (Frame). The channels common to all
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
// (the attach option resumeOffset) and continues where it stopped.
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
// The protocol is alpha with the API: until a release carries it, anything here
// may change. From that release on it grows by addition only. A channel, a control
// type and a reason are never renumbered, renamed or used again, and a removed one
// stays reserved. A reader drops and counts a channel or a control type it does
// not know, and the stream lives on up to MaxUnknownFrames. Reasons, end reasons
// and control types are open sets: treat an unknown value as the general case.
package wire
