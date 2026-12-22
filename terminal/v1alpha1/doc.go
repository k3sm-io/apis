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

// Package terminalv1alpha1 holds the terminal.k3sm.io/v1alpha1 API: the
// TerminalSession resource, a terminal that keeps running in a pod while people
// come and go, and the stream protocol a viewer speaks to it.
//
// # The object
//
// A TerminalSession is namespaced and lives beside its pod. It has no storage of
// its own and no CustomResourceDefinition: a server of this group answers from
// the nodes, where the session lives, so an object exists exactly as long as the
// session does. A session ends with its command, its container or its idle limit,
// and its last output and exit code stay readable for a while after that.
//
// A session is addressed by namespace and name in the cluster whose API serves
// it, and its pod and node by name. Nothing here carries an IP address: one
// address can mean different machines on different networks.
//
// It differs from `kubectl exec` and `kubectl attach` in what outlives what: an
// exec ends with its connection, while a session runs on with no viewer attached.
// Any number of viewers watch at once, and a viewer that attaches gets the recent
// output first.
//
// # Rights
//
// Two subresources name the two rights, so a role grants them apart:
// terminalsessions/attach to watch and terminalsessions/input to type.
//
// # The stream
//
// The attach subresource upgrades to a WebSocket with the subprotocol
// Subprotocol. Every message is binary: one channel byte, then the payload
// (Frame). The channels are 0 input, 1 output, 3 status, 4 resize and 5 control;
// 0, 1, 3 and 4 match the numbers `kubectl exec` uses. See Channel for each
// payload.
//
// Output offsets count the session's output bytes from 0. The first message a
// viewer gets is a cursor control message with the offset its output starts at,
// and each output byte advances that offset by one. A gap control message moves
// it: a viewer that falls behind loses output and is told how much, and never
// slows the session. A viewer that reconnects passes its offset
// (TerminalAttachOptions.ResumeOffset) and continues where it stopped.
//
// One viewer at a time holds the writer seat. Its input is typed and its size is
// the terminal's. Input is numbered and acknowledged; input older than
// MaxInputAge is discarded, never typed late.
//
// # Compatibility
//
// The API is alpha: fields may change incompatibly between releases. The stream
// is versioned by its subprotocol and grows by addition only. A reader skips a
// channel, a control type and a JSON field it does not know, so a server and a
// client one release apart in either direction work together. Phases, reasons and
// control types are open sets: treat an unknown value as the general case.
//
// The package builds pure Go and imports nothing from another k3sm.io module.
package terminalv1alpha1
