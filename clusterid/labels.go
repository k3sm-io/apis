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

package clusterid

// The labels on a Node that say which cluster it belongs to. Every valid
// MemberName and every valid ID is a valid Kubernetes label value.
const (
	// LabelMemberCluster is the Node label whose value is the MemberName of the
	// node's cluster.
	LabelMemberCluster = "k3sm.io/member-cluster"
	// LabelMemberClusterID is the Node label whose value is the ID of the node's
	// cluster.
	LabelMemberClusterID = "k3sm.io/member-cluster-id"
)
