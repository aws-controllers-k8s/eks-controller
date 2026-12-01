# Copyright Amazon.com Inc. or its affiliates. All Rights Reserved.
#
# Licensed under the Apache License, Version 2.0 (the "License"). You may
# not use this file except in compliance with the License. A copy of the
# License is located at
#
#	 http://aws.amazon.com/apache2.0/
#
# or in the "license" file accompanying this file. This file is distributed
# on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either
# express or implied. See the License for the specific language governing
# permissions and limitations under the License.

"""Bootstrappable IAM workload identity resources for the EKS Pod Identity
workload identity tests.
"""

import time
from dataclasses import dataclass, field

import boto3
from acktest import resources
from acktest.bootstrapping import Bootstrappable

SCHEME_SPIFFE = "SPIFFE"

DELETION_WAIT_PERIODS = 30
DELETION_WAIT_PERIOD_SECONDS = 10


@dataclass
class WorkloadIdentityProvider(Bootstrappable):
    """A SPIFFE workload identity provider. IAM manages its JWT signer."""
    # Inputs
    name_prefix: str
    workload_identity_domain: str = ""

    # Outputs
    name: str = field(init=False)
    arn: str = field(default="", init=False)

    def __post_init__(self):
        # Kept short so the derived domain fits WorkloadIdentityDomain's
        # 64-character limit.
        self.name = resources.random_suffix_name(self.name_prefix, 32)
        if not self.workload_identity_domain:
            self.workload_identity_domain = f"{self.name}.ack.test"

    @property
    def iam_client(self):
        return boto3.client("iam", region_name=self.region)

    def bootstrap(self):
        """Creates the provider. IAM creates and manages its JWT signer."""
        super().bootstrap()
        provider = self.iam_client.create_workload_identity_provider(
            ProviderName=self.name,
            Scheme=SCHEME_SPIFFE,
            WorkloadIdentityDomain=self.workload_identity_domain,
        )
        self.arn = provider["Arn"]

    def cleanup(self):
        """Deletes the provider and waits for the deletion task to finish."""
        if self.arn:
            try:
                task = self.iam_client.delete_workload_identity_provider(
                    WorkloadIdentityProviderArn=self.arn,
                )
            except self.iam_client.exceptions.NoSuchEntityException:
                task = {}

            task_id = task.get("DeletionTaskId")
            if task_id:
                for _ in range(DELETION_WAIT_PERIODS):
                    status = self.iam_client.get_workload_identity_provider_deletion_status(
                        DeletionTaskId=task_id,
                    )["Status"]
                    if status == "SUCCEEDED":
                        break
                    if status == "FAILED":
                        raise Exception(f"deleting workload identity provider {self.arn} failed")
                    time.sleep(DELETION_WAIT_PERIOD_SECONDS)
                else:
                    raise Exception(f"timed out deleting workload identity provider {self.arn}")
        super().cleanup()


@dataclass
class WorkloadIdentityTemplate(Bootstrappable):
    """A workload identity template that renders an EKS workload's cluster,
    namespace and service account into its SPIFFE ID path.
    """
    # Inputs
    name_prefix: str
    attestation_policy: str
    path_prefix: str = "eks/ack"
    path_pattern: str = (
        "{aws:WorkloadAttestation/aws/eks/ClusterName}"
        "/{aws:WorkloadAttestation/aws/eks/Namespace}"
        "/{aws:WorkloadAttestation/aws/eks/ServiceAccount}"
    )

    # Subresources
    provider: WorkloadIdentityProvider = field(default=None)

    # Outputs
    name: str = field(init=False)
    arn: str = field(default="", init=False)

    def __post_init__(self):
        self.name = resources.random_suffix_name(self.name_prefix, 63)

    @property
    def iam_client(self):
        return boto3.client("iam", region_name=self.region)

    def bootstrap(self):
        """Creates the template on the provider subresource."""
        super().bootstrap()
        template = self.iam_client.create_workload_identity_template(
            Name=self.name,
            WorkloadIdentityProviderArn=self.provider.arn,
            PathPrefix=self.path_prefix,
            PathPattern=self.path_pattern,
            AttestationPolicy=self.attestation_policy,
        )
        self.arn = template["Arn"]

    def cleanup(self):
        """Deletes the template before its provider."""
        if self.arn:
            try:
                self.iam_client.delete_workload_identity_template(
                    WorkloadIdentityTemplateArn=self.arn,
                )
            except self.iam_client.exceptions.NoSuchEntityException:
                pass
        super().cleanup()
