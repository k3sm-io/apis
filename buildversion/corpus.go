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

package buildversion

import _ "embed"

// Corpus is testdata/build-versions.txt: one case per line, in three columns
// with one space between them. They are the expected class as Class.String
// spells it, the expected Version.Tier with "-" for the empty string, and the
// version string up to the end of the line. A version may start or end with a
// space, so a reader must not trim a line. Blank lines and lines starting with
// "#" are not cases. A reader of the grammar in another module runs every case.
// Treat it as read-only.
//
//go:embed testdata/build-versions.txt
var Corpus string
