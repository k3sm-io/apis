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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"
)

// MaxSessionNameLength is the longest metadata.name of a PodSession.
const MaxSessionNameLength = validation.DNS1123SubdomainMaxLength

var (
	// ErrKindNotSupported reports a spec.kind this version does not know. A
	// server answers it with ReasonKindNotSupported.
	ErrKindNotSupported = errors.New("connect: kind not supported")
	// ErrInvalidSession reports a PodSession that does not follow the API. A
	// server answers it as invalid.
	ErrInvalidSession = errors.New("connect: invalid pod session")
)

// DecodeCreate decodes the JSON of a PodSession to be created. It reads spec.kind
// first, so a kind this version does not know is ErrKindNotSupported whatever
// else the spec holds. A field it does not know in the spec of a known kind is
// ErrInvalidSession. It does not check the values of the other fields.
//
// An object that was read, rather than sent to be created, is decoded with
// encoding/json, which ignores what it does not know.
func DecodeCreate(data []byte) (*PodSession, error) {
	var raw struct {
		Spec json.RawMessage `json:"spec"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSession, err)
	}
	var head struct {
		Kind string `json:"kind"`
	}
	if len(raw.Spec) > 0 {
		if err := json.Unmarshal(raw.Spec, &head); err != nil {
			return nil, fmt.Errorf("%w: spec: %w", ErrInvalidSession, err)
		}
	}
	if head.Kind == "" {
		return nil, fmt.Errorf("%w: spec.kind is required", ErrInvalidSession)
	}
	if _, ok := LookupKind(head.Kind); !ok {
		return nil, fmt.Errorf("%w: %q", ErrKindNotSupported, head.Kind)
	}
	dec := json.NewDecoder(bytes.NewReader(raw.Spec))
	dec.DisallowUnknownFields()
	if err := dec.Decode(new(PodSessionSpec)); err != nil {
		return nil, fmt.Errorf("%w: spec: %w", ErrInvalidSession, err)
	}
	s := new(PodSession)
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSession, err)
	}
	return s, nil
}

// SessionName returns the metadata.name of a session: its pod, its container and
// its name within the container, joined with dots. It is ErrInvalidSession when
// the container or the session is not a DNS label, the pod is not a DNS
// subdomain, or the whole is longer than MaxSessionNameLength.
func SessionName(podName, container, session string) (string, error) {
	for _, l := range []struct{ what, value string }{{"container", container}, {"session", session}} {
		if msgs := validation.IsDNS1123Label(l.value); len(msgs) > 0 {
			return "", fmt.Errorf("%w: %s name %q: %s", ErrInvalidSession, l.what, l.value, msgs[0])
		}
	}
	if msgs := validation.IsDNS1123Subdomain(podName); len(msgs) > 0 {
		return "", fmt.Errorf("%w: pod name %q: %s", ErrInvalidSession, podName, msgs[0])
	}
	name := podName + "." + container + "." + session
	if len(name) > MaxSessionNameLength {
		return "", fmt.Errorf("%w: name of %d characters, the most is %d", ErrInvalidSession, len(name), MaxSessionNameLength)
	}
	return name, nil
}

// ParseSessionName splits the metadata.name of a session into what SessionName
// joined. A pod's name may hold dots, so it reads from the right.
func ParseSessionName(name string) (podName, container, session string, err error) {
	rest, session, ok := cutLast(name)
	if ok {
		podName, container, ok = cutLast(rest)
	}
	if !ok {
		return "", "", "", fmt.Errorf("%w: name %q is not <pod>.<container>.<session>", ErrInvalidSession, name)
	}
	if _, err := SessionName(podName, container, session); err != nil {
		return "", "", "", err
	}
	return podName, container, session, nil
}

// cutLast cuts s around its last dot.
func cutLast(s string) (before, after string, found bool) {
	i := strings.LastIndexByte(s, '.')
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+1:], true
}
