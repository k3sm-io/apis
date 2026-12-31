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

// Package clusterid defines the identity of a cluster among several clusters: the
// ID that tells it apart, the name it is known by, and the Node labels that carry
// the two.
//
// An ID is 128 random bits, written as 26 characters of lowercase RFC 4648 base32
// without padding. Two clusters that mint an ID without knowing of each other get
// different ones. Every ID has exactly one spelling, so two IDs are the same if
// and only if their strings are equal: Parse folds no case, trims nothing, and
// refuses a last character whose unused bits are not zero. The ID of 128 zero bits is
// not valid, because it is the value a broken source of randomness yields.
//
// An ID is an identifier and not a secret. Knowing one proves nothing about who
// presents it.
//
// A MemberName is a DNS-1123 label chosen by a person. The package checks its form
// only. Whether a name is unique among the clusters is for the caller to check.
//
// ID and MemberName are string types, so a conversion or a decoder can produce a
// value that nobody checked. A reader of untrusted data calls Parse or
// ParseMemberName, or Validate on a decoded value. The zero value of each type is
// not valid.
package clusterid
