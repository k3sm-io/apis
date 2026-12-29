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
	"errors"
	"fmt"
	"time"
)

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
	// MaxCommandArgs is the most elements a terminal's command has.
	MaxCommandArgs = 256
	// MaxCommandBytes is the most bytes the elements of a terminal's command have
	// together.
	MaxCommandBytes = 32 << 10
	// MaxAttachmentIDBytes is the longest attachment ID. It is printable ASCII
	// (CheckAttachment).
	MaxAttachmentIDBytes = 128
	// MaxLabelBytes is the longest label of an attachment. It is printable ASCII
	// (CheckAttachment).
	MaxLabelBytes = 128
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

// ErrInvalidAttachment reports an attachment ID or a label that does not follow
// the API. A server answers it as invalid.
var ErrInvalidAttachment = errors.New("connect: invalid attachment")

// CheckAttachment returns ErrInvalidAttachment when a client's attachment ID or
// label is longer than MaxAttachmentIDBytes or MaxLabelBytes, or holds a byte that
// is not printable ASCII (0x20 to 0x7e): others see both, some of them on a
// terminal. Either may be empty.
func CheckAttachment(attachmentID, label string) error {
	for _, f := range []struct {
		what, value string
		most        int
	}{
		{"attachment ID", attachmentID, MaxAttachmentIDBytes},
		{"label", label, MaxLabelBytes},
	} {
		if len(f.value) > f.most {
			return fmt.Errorf("%w: %s of %d bytes, the most is %d", ErrInvalidAttachment, f.what, len(f.value), f.most)
		}
		for i := range len(f.value) {
			if c := f.value[i]; c < 0x20 || c > 0x7e {
				return fmt.Errorf("%w: %s holds byte %#02x, which is not printable ASCII", ErrInvalidAttachment, f.what, c)
			}
		}
	}
	return nil
}

// CheckCommand returns ErrInvalidSession when a terminal's command is over
// MaxCommandArgs or MaxCommandBytes. The error does not quote the command.
func CheckCommand(command []string) error {
	if len(command) > MaxCommandArgs {
		return fmt.Errorf("%w: command of %d elements, the most is %d", ErrInvalidSession, len(command), MaxCommandArgs)
	}
	n := 0
	for _, arg := range command {
		n += len(arg)
	}
	if n > MaxCommandBytes {
		return fmt.Errorf("%w: command of %d bytes, the most is %d", ErrInvalidSession, n, MaxCommandBytes)
	}
	return nil
}
