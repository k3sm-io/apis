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

// Package buildversion is the grammar of a k3sm build version: which build tier a
// version string names, and whether the string is a form k3sm writes at all.
//
// The forms, each with an optional leading "v":
//
//	X.Y.Z            a release
//	X.Y.Z-rc.N       a cut release candidate, N from 1
//	X.Y.Z-rc.0.C     an rc build that was never cut (a roll build)
//	X.Y.Z-full.C     a build of the full build tier
//	X.Y.Z-test.C     a build of the test build tier
//
// C counts builds. The last three may carry a tail naming the source commit,
// "+" and exactly 12 lowercase hex digits, and after it ".dirty" when the tree
// was modified. A node reports its version with that "+" written as ".", because
// a kubelet version already holds one "+". Both spellings parse to the same
// Version. The commit is read by its position, so one made only of digits, or
// one that starts with a zero, is still a commit.
//
// A missing leading "v" is accepted here. A writer or a check that requires the
// "v", as a release tag does, enforces that itself.
//
// A build from a modified tree is ClassUnknown with ErrDirty, so a caller that
// looks only at the class refuses it. It is the one unknown version whose fields
// Parse fills in, for display and for a refusal message.
//
// X.Y.Z-rc.0 has a class of its own, ClassCandidateZero. It is never cut, and a
// gate must not accept it.
//
// Every other string is ClassUnknown, and Parse says why with one of the
// package's sentinel errors. That includes the development, snapshot and Go
// pseudo-version forms of older builds, and any string over a limit: 128 bytes,
// 8 dot-separated identifiers after X.Y.Z, 4 digits for N, 9 digits for any
// other number, ASCII only.
//
// Relate says whether one version is older than, the same as or newer than
// another. Only versions of one kind have an order: releases and cut candidates
// together, and roll, full and test builds each among themselves. Every other
// pair is NotComparable, the zero value of Relation. The order of roll, full and
// test builds is for display only. A port in another language gives the same four
// answers, with "not comparable" as the default.
//
// A class says what a string is; whether to accept it is the caller's policy. A
// caller decides from Class, with a list of the classes it allows, and never from
// Tier, from the other fields or from a nil error. A caller that sees
// ClassUnknown never compares the version, whatever its other fields hold.
//
// Corpus is the table of cases every reader of the grammar is held to,
// whatever language it is written in. It cannot show that a reader has the
// length and identifier limits, because its rows for those two are malformed
// either way. A port in another language carries its own tests of the limits.
//
// The package imports only the standard library.
package buildversion
