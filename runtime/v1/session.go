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

package runtimev1

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// SessionKind returns the kind of the session to open: the name of the member of
// options that is set. When none is, which is also how a kind newer than this
// build arrives, it returns an UNIMPLEMENTED status error for the server to answer
// with.
func (x *OpenSessionRequest) SessionKind() (string, error) {
	m := x.ProtoReflect()
	f := m.WhichOneof(m.Descriptor().Oneofs().ByName("options"))
	if f == nil {
		return "", status.Error(codes.Unimplemented, "the session's kind is not set or not supported")
	}
	return string(f.Name()), nil
}
