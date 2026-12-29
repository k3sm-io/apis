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
	"regexp"
	"strings"
)

// ErrInvalidSession reports a session, its name or its command that does not
// follow the API. A server answers it as invalid.
var ErrInvalidSession = errors.New("connect: invalid pod session")

const (
	// MaxSessionNameLength is the longest metadata.name of a PodSession, the
	// length of a DNS subdomain.
	MaxSessionNameLength = 253
	// maxLabelLength is the length of a DNS label.
	maxLabelLength = 63
)

// SessionName returns the metadata.name of a session: its pod, its container and
// its name within the container, joined with dots. It is ErrInvalidSession when
// the container or the session is not a DNS label, the pod is not a DNS
// subdomain, or the whole is longer than MaxSessionNameLength.
func SessionName(podName, container, session string) (string, error) {
	for _, l := range []struct{ what, value string }{{"container", container}, {"session", session}} {
		if msg := checkLabel(l.value); msg != "" {
			return "", fmt.Errorf("%w: %s name %q: %s", ErrInvalidSession, l.what, l.value, msg)
		}
	}
	if msg := checkSubdomain(podName); msg != "" {
		return "", fmt.Errorf("%w: pod name %q: %s", ErrInvalidSession, podName, msg)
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

// The DNS name rules of RFC 1123, as Kubernetes applies them to object names. The
// patterns and messages are those of k8s.io/apimachinery
// pkg/util/validation/validation.go (Apache-2.0), which this package cannot import.
const (
	labelPattern     = "[a-z0-9]([-a-z0-9]*[a-z0-9])?"
	subdomainPattern = labelPattern + "(\\." + labelPattern + ")*"
)

var (
	labelRegexp     = regexp.MustCompile("^" + labelPattern + "$")
	subdomainRegexp = regexp.MustCompile("^" + subdomainPattern + "$")
)

// checkLabel returns what is wrong with s as a DNS label, or "".
func checkLabel(s string) string {
	switch {
	case len(s) > maxLabelLength:
		return fmt.Sprintf("must be no more than %d characters", maxLabelLength)
	case labelRegexp.MatchString(s):
		return ""
	case subdomainRegexp.MatchString(s):
		return "must not contain dots"
	}
	return "a lowercase RFC 1123 label must consist of lower case alphanumeric characters or '-', and must start and end with an alphanumeric character" +
		" (e.g. 'my-name',  or '123-abc', regex used for validation is '" + labelPattern + "')"
}

// checkSubdomain returns what is wrong with s as a DNS subdomain, or "".
func checkSubdomain(s string) string {
	switch {
	case len(s) > MaxSessionNameLength:
		return fmt.Sprintf("must be no more than %d characters", MaxSessionNameLength)
	case subdomainRegexp.MatchString(s):
		return ""
	}
	return "a lowercase RFC 1123 subdomain must consist of lower case alphanumeric characters, '-' or '.', and must start and end with an alphanumeric character" +
		" (e.g. 'example.com', regex used for validation is '" + subdomainPattern + "')"
}
