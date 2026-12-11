// Copyright Amazon.com Inc. or its affiliates. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License"). You may
// not use this file except in compliance with the License. A copy of the
// License is located at
//
//     http://aws.amazon.com/apache2.0/
//
// or in the "license" file accompanying this file. This file is distributed
// on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either
// express or implied. See the License for the specific language governing
// permissions and limitations under the License.

package pod_identity_association

import (
	"context"

	svcapitypes "github.com/aws-controllers-k8s/eks-controller/apis/v1alpha1"
	"github.com/aws-controllers-k8s/eks-controller/pkg/tags"
	ackcompare "github.com/aws-controllers-k8s/runtime/pkg/compare"
	ackrtlog "github.com/aws-controllers-k8s/runtime/pkg/runtime/log"
	svcsdk "github.com/aws/aws-sdk-go-v2/service/eks"
)

var syncTags = tags.SyncTags

func (rm *resourceManager) getAssociationID(ctx context.Context, r *resource) (id *string, err error) {
	rlog := ackrtlog.FromContext(ctx)
	exit := rlog.Trace("rm.getAssociationID")
	defer func() {
		exit(err)
	}()

	// ClusterName is a required field for ListPodIdentityAssociations operation
	// we treat an undefined ClusterName as not found.
	if r.ko.Spec.ClusterName == nil {
		return nil, nil
	}

	resp, err := rm.sdkapi.ListPodIdentityAssociations(ctx, &svcsdk.ListPodIdentityAssociationsInput{
		ClusterName:    r.ko.Spec.ClusterName,
		Namespace:      r.ko.Spec.Namespace,
		ServiceAccount: r.ko.Spec.ServiceAccount,
	})
	if err != nil {
		return nil, err
	}

	// if more than one are returned, we don't want to manage them
	// and treat it as not found
	if len(resp.Associations) != 1 {
		return nil, nil
	}

	// expect Namespace, ClusterName, and ServiceAccount defined by the user
	// to match the returned association
	pia := resp.Associations[0]
	if !isPtrEqual(pia.ClusterName, r.ko.Spec.ClusterName) ||
		!isPtrEqual(pia.Namespace, r.ko.Spec.Namespace) ||
		!isPtrEqual(pia.ServiceAccount, r.ko.Spec.ServiceAccount) {
		return nil, nil
	}

	return resp.Associations[0].AssociationId, nil

}

func isPtrEqual(a, b *string) bool {
	// we expect both to be non-nil, return false otherwise
	if a == nil {
		return false
	}
	if b == nil {
		return false
	}
	return *a == *b
}

// customPreCompare compares workloadIdentityConfig, which generator.yaml
// excludes from the generated comparison.
//
// Only members the desired spec sets are compared. Omitting the block, or a
// member, leaves the value in EKS unmanaged: the update request leaves it out,
// so EKS keeps its current value. Deleting the block does not disable workload
// identity; set enabled: false to turn it off. ARNs set to "" are compared, so
// clearing them works, and EKS omits cleared ARNs, so nil and "" are equal.
func customPreCompare(delta *ackcompare.Delta, a, b *resource) {
	aw, bw := a.ko.Spec.WorkloadIdentityConfig, b.ko.Spec.WorkloadIdentityConfig
	if aw == nil {
		return
	}
	if bw == nil {
		bw = &svcapitypes.WorkloadIdentityConfigRequest{}
	}
	if aw.Enabled != nil && (bw.Enabled == nil || *aw.Enabled != *bw.Enabled) {
		delta.Add("Spec.WorkloadIdentityConfig.Enabled", aw.Enabled, bw.Enabled)
	}
	if aw.ProviderARN != nil && !equalStrings(aw.ProviderARN, bw.ProviderARN) {
		delta.Add("Spec.WorkloadIdentityConfig.ProviderARN", aw.ProviderARN, bw.ProviderARN)
	}
	if aw.TemplateARN != nil && !equalStrings(aw.TemplateARN, bw.TemplateARN) {
		delta.Add("Spec.WorkloadIdentityConfig.TemplateARN", aw.TemplateARN, bw.TemplateARN)
	}
}

// equalStrings returns true if both strings are equal, treating nil and ""
// as equal.
func equalStrings(a, b *string) bool {
	if a == nil {
		return b == nil || *b == ""
	}
	if b == nil {
		return *a == ""
	}
	return *a == *b
}
