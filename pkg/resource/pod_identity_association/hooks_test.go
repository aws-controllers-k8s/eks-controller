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
	"encoding/json"
	"strings"
	"testing"

	ackcompare "github.com/aws-controllers-k8s/runtime/pkg/compare"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/stretchr/testify/assert"

	svcapitypes "github.com/aws-controllers-k8s/eks-controller/apis/v1alpha1"
)

func newPIA(cfg *svcapitypes.WorkloadIdentityConfigRequest) *resource {
	return &resource{ko: &svcapitypes.PodIdentityAssociation{
		Spec: svcapitypes.PodIdentityAssociationSpec{WorkloadIdentityConfig: cfg},
	}}
}

func TestWorkloadIdentityARNDelta(t *testing.T) {
	const provider = "arn:aws:iam::111122223333:workload-identity-provider/p"
	const template = "arn:aws:iam::111122223333:workload-identity-template/t"
	cases := []struct {
		name                            string
		desiredProvider, latestProvider *string
		desiredTemplate, latestTemplate *string
		wantDiffs                       []string
	}{
		{
			name:            "ARNs cleared with empty strings, EKS omits them",
			desiredProvider: aws.String(""), desiredTemplate: aws.String(""),
		},
		{
			name:            "same ARNs",
			desiredProvider: aws.String(provider), latestProvider: aws.String(provider),
			desiredTemplate: aws.String(template), latestTemplate: aws.String(template),
		},
		{
			name:            "clearing ARNs that are set",
			desiredProvider: aws.String(""), latestProvider: aws.String(provider),
			desiredTemplate: aws.String(""), latestTemplate: aws.String(template),
			wantDiffs: []string{"Spec.WorkloadIdentityConfig.ProviderARN", "Spec.WorkloadIdentityConfig.TemplateARN"},
		},
		{
			name:            "changing the template only",
			desiredProvider: aws.String(provider), latestProvider: aws.String(provider),
			desiredTemplate: aws.String(template + "2"), latestTemplate: aws.String(template),
			wantDiffs: []string{"Spec.WorkloadIdentityConfig.TemplateARN"},
		},
		{
			name:            "setting ARNs that are absent",
			desiredProvider: aws.String(provider), desiredTemplate: aws.String(template),
			wantDiffs: []string{"Spec.WorkloadIdentityConfig.ProviderARN", "Spec.WorkloadIdentityConfig.TemplateARN"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			desired := newPIA(&svcapitypes.WorkloadIdentityConfigRequest{
				Enabled: aws.Bool(false), ProviderARN: c.desiredProvider, TemplateARN: c.desiredTemplate,
			})
			latest := newPIA(&svcapitypes.WorkloadIdentityConfigRequest{
				Enabled: aws.Bool(false), ProviderARN: c.latestProvider, TemplateARN: c.latestTemplate,
			})
			delta := newResourceDelta(desired, latest)
			for _, p := range []string{
				"Spec.WorkloadIdentityConfig.ProviderARN",
				"Spec.WorkloadIdentityConfig.TemplateARN",
			} {
				assert.Equal(t, contains(c.wantDiffs, p), delta.DifferentAt(p), p)
			}
			assert.Len(t, delta.Differences, len(c.wantDiffs))
		})
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func TestWorkloadIdentityConfigNilParent(t *testing.T) {
	// Omitting the block leaves workload identity unmanaged.
	enabled := newPIA(&svcapitypes.WorkloadIdentityConfigRequest{Enabled: aws.Bool(true)})
	assert.False(t, newResourceDelta(newPIA(nil), enabled).DifferentExcept(""))
	assert.False(t, newResourceDelta(newPIA(nil), newPIA(nil)).DifferentExcept(""))
}

func TestWorkloadIdentityConfigBlockDelta(t *testing.T) {
	const provider = "arn:aws:iam::111122223333:workload-identity-provider/p"
	const template = "arn:aws:iam::111122223333:workload-identity-template/t"
	enabled := &svcapitypes.WorkloadIdentityConfigRequest{
		Enabled: aws.Bool(true), ProviderARN: aws.String(provider), TemplateARN: aws.String(template),
	}
	cases := []struct {
		name            string
		desired, latest *svcapitypes.WorkloadIdentityConfigRequest
		wantDiffs       []string
	}{
		{
			name:    "empty block, EKS omits it",
			desired: &svcapitypes.WorkloadIdentityConfigRequest{},
		},
		{
			name: "block with only empty ARNs, EKS omits it",
			desired: &svcapitypes.WorkloadIdentityConfigRequest{
				ProviderARN: aws.String(""), TemplateARN: aws.String(""),
			},
		},
		{
			name:   "no block against an empty block",
			latest: &svcapitypes.WorkloadIdentityConfigRequest{},
		},
		{
			name:    "empty block against an enabled config (unmanaged)",
			desired: &svcapitypes.WorkloadIdentityConfigRequest{},
			latest:  enabled,
		},
		{
			name:      "disabled block, EKS has none",
			desired:   &svcapitypes.WorkloadIdentityConfigRequest{Enabled: aws.Bool(false)},
			wantDiffs: []string{"Spec.WorkloadIdentityConfig.Enabled"},
		},
		{
			name:   "no block, EKS has an enabled config (unmanaged)",
			latest: enabled,
		},
		{
			name:    "enabled without ARNs, EKS keeps its ARNs (unmanaged)",
			desired: &svcapitypes.WorkloadIdentityConfigRequest{Enabled: aws.Bool(true)},
			latest:  enabled,
		},
		{
			name: "ARNs without enabled, EKS keeps enabled (unmanaged)",
			desired: &svcapitypes.WorkloadIdentityConfigRequest{
				ProviderARN: aws.String(provider), TemplateARN: aws.String(template),
			},
			latest: enabled,
		},
		{
			name:      "clearing ARNs leaves enabled unmanaged",
			desired:   &svcapitypes.WorkloadIdentityConfigRequest{ProviderARN: aws.String(""), TemplateARN: aws.String("")},
			latest:    enabled,
			wantDiffs: []string{"Spec.WorkloadIdentityConfig.ProviderARN", "Spec.WorkloadIdentityConfig.TemplateARN"},
		},
		{
			name: "disabling an enabled config",
			desired: &svcapitypes.WorkloadIdentityConfigRequest{
				Enabled: aws.Bool(false), ProviderARN: aws.String(provider), TemplateARN: aws.String(template),
			},
			latest:    enabled,
			wantDiffs: []string{"Spec.WorkloadIdentityConfig.Enabled"},
		},
		{
			name:    "same enabled config",
			desired: enabled,
			latest:  enabled,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			delta := newResourceDelta(newPIA(c.desired), newPIA(c.latest))
			var got []string
			for _, d := range delta.Differences {
				got = append(got, pathString(t, d.Path))
			}
			assert.ElementsMatch(t, c.wantDiffs, got)
		})
	}
}

// pathString returns a delta path as "Spec.Field.Subfield". compare.Path
// keeps its parts unexported, so read them back from its JSON form.
func pathString(t *testing.T, p ackcompare.Path) string {
	b, err := p.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var v struct{ Parts []string }
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return strings.Join(v.Parts, ".")
}
