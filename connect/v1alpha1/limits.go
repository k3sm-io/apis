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

import "time"

// Limits and defaults of a session. The node enforces them itself, whatever a
// server in front of it checked.
const (
	// DefaultReplayBytes is the output kept when the spec names no size.
	DefaultReplayBytes = 1 << 20
	// MaxReplayBytes is the most output a session may keep.
	MaxReplayBytes = 4 << 20
	// MaxSessionsPerContainer is the most sessions one container holds, ended
	// ones that are still readable included.
	MaxSessionsPerContainer = 8
	// MaxAttachmentsPerSession is the most clients attached to one session.
	MaxAttachmentsPerSession = 16
	// MaxPendingInputBytes is the most input one session holds that is not yet
	// written. Input past it is refused.
	MaxPendingInputBytes = 256 << 10
	// MaxAttachmentKeysPerSession is the most attachments whose last input
	// sequence one session remembers. Input of a further one is refused, and none
	// is forgotten.
	MaxAttachmentKeysPerSession = 256
	// DefaultIdleTTL ends a session with no attachment when the spec names no
	// time.
	DefaultIdleTTL = 24 * time.Hour
	// MaxIdleTTL is the longest idle time a spec may name.
	MaxIdleTTL = 7 * 24 * time.Hour
	// DefaultExitTTL is how long an ended session stays readable.
	DefaultExitTTL = 10 * time.Minute
	// MaxExitTTL is the longest an ended session may stay readable.
	MaxExitTTL = time.Hour
)

// Limits of the attach stream.
const (
	// MaxFrameBytes is the most a message holds, its channel byte included. A
	// reader closes the stream on a longer one.
	MaxFrameBytes = 64 << 10
	// MaxInputBytes is the most data one input message carries: what is left of
	// a message after its channel byte and the input header.
	MaxInputBytes = MaxFrameBytes - 1 - inputHeaderBytes
	// MaxUnknownFrames is how many messages of one attachment a reader drops
	// because it does not know their channel or control type. It closes the
	// stream on the next one.
	MaxUnknownFrames = 100
	// PingInterval is how often a server pings a client.
	PingInterval = 30 * time.Second
	// MaxMissedPings is how many pings in a row a client may miss before the
	// server closes its attachment.
	MaxMissedPings = 2
)

// Properties of the terminal kind.
const (
	// TerminalInputExpiry is how old input may be when it reaches the terminal. A
	// client drops unacknowledged input at this age instead of sending it again,
	// and the session refuses what arrives or waits longer.
	TerminalInputExpiry = 5 * time.Second
	// DefaultColumns and DefaultRows are the terminal's size until a client sets
	// one.
	DefaultColumns = 80
	DefaultRows    = 24
)
