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
	"io"
	"strings"
	"unicode"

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
// other fields the spec holds. For a known kind it is ErrInvalidSession when:
//
//   - the object or its spec names a field twice, in any mix of upper and lower
//     case;
//   - the spec has a field this version does not know;
//   - the member of the spec that matches spec.kind is unset, or another is set;
//   - metadata.name is set and is not what SessionName makes of the spec's pod and
//     container and a session name. An empty name is left for the server;
//   - the terminal's command is over its limits (CheckCommand).
//
// It does not check the values of the other fields. The status of the result is
// empty whatever the client sent: only a server writes it.
//
// An object that was read, rather than sent to be created, is decoded with
// encoding/json, which ignores what it does not know.
func DecodeCreate(data []byte) (*PodSession, error) {
	top, err := objectFields(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSession, err)
	}
	rawSpec := top.get("spec")
	if rawSpec == nil {
		return nil, fmt.Errorf("%w: spec is required", ErrInvalidSession)
	}
	spec, err := objectFields(rawSpec)
	if err != nil {
		return nil, fmt.Errorf("%w: spec: %w", ErrInvalidSession, err)
	}
	var kind string
	if err := spec.decode("kind", &kind); err != nil {
		return nil, fmt.Errorf("%w: spec: %w", ErrInvalidSession, err)
	}
	if kind == "" {
		return nil, fmt.Errorf("%w: spec.kind is required", ErrInvalidSession)
	}
	if _, ok := LookupKind(kind); !ok {
		return nil, fmt.Errorf("%w: %q", ErrKindNotSupported, kind)
	}

	// Each part is decoded from the bytes checked above, and status from none.
	s := new(PodSession)
	dec := json.NewDecoder(bytes.NewReader(rawSpec))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s.Spec); err != nil {
		return nil, fmt.Errorf("%w: spec: %w", ErrInvalidSession, err)
	}
	if err := errors.Join(
		top.decode("apiVersion", &s.APIVersion),
		top.decode("kind", &s.Kind),
		top.decode("metadata", &s.ObjectMeta),
	); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSession, err)
	}
	if err := checkMembers(s.Spec.Kind, s.Spec.members()); err != nil {
		return nil, err
	}
	if s.Spec.Terminal != nil {
		if err := CheckCommand(s.Spec.Terminal.Command); err != nil {
			return nil, err
		}
	}
	if s.Name != "" {
		pod, container, _, err := ParseSessionName(s.Name)
		if err != nil {
			return nil, err
		}
		if pod != s.Spec.PodName || container != s.Spec.Container {
			return nil, fmt.Errorf("%w: name %q is not of pod %q and container %q", ErrInvalidSession, s.Name, s.Spec.PodName, s.Spec.Container)
		}
	}
	return s, nil
}

// CheckCommand returns ErrInvalidSession when a TerminalSpec.Command is over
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

// members returns, for each kind, whether the spec's member of that kind is set.
func (in *PodSessionSpec) members() map[string]bool {
	return map[string]bool{KindTerminal: in.Terminal != nil}
}

// checkMembers returns ErrInvalidSession unless the member of kind is set and no
// other is.
func checkMembers(kind string, members map[string]bool) error {
	if !members[kind] {
		return fmt.Errorf("%w: spec.%s is required for its kind", ErrInvalidSession, kind)
	}
	for name, set := range members {
		if set && name != kind {
			return fmt.Errorf("%w: spec.%s is set and the kind is %s", ErrInvalidSession, name, kind)
		}
	}
	return nil
}

// field is one member of a JSON object.
type field struct {
	name  string
	value json.RawMessage
}

// fields is the members of a JSON object, no two with names equal under case
// folding.
type fields []field

// objectFields splits a JSON object into its members. It refuses anything but one
// object, and a name used twice under case folding: encoding/json matches names
// that way, and would merge the two or take the last.
func objectFields(data []byte) (fields, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if tok != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	var out fields
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		name, ok := tok.(string)
		if !ok {
			return nil, errors.New("a field name is not a string")
		}
		folded := foldName(name)
		if seen[folded] {
			return nil, fmt.Errorf("field %q is set twice", name)
		}
		seen[folded] = true
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		out = append(out, field{name, value})
	}
	if _, err := dec.Token(); err != nil { // the closing brace
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("data after the JSON object")
	}
	return out, nil
}

// foldName maps names that are equal under strings.EqualFold to one string.
func foldName(name string) string {
	return strings.Map(func(r rune) rune {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		return least
	}, name)
}

// get returns the value of the member that encoding/json would match to name, or
// nil when there is none.
func (f fields) get(name string) json.RawMessage {
	for _, m := range f {
		if strings.EqualFold(m.name, name) {
			return m.value
		}
	}
	return nil
}

// decode decodes the member of that name into v, and leaves v alone when there is
// none.
func (f fields) decode(name string, v any) error {
	value := f.get(name)
	if value == nil {
		return nil
	}
	if err := json.Unmarshal(value, v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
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
