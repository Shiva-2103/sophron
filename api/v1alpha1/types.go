// Package v1alpha1 holds Sophron's custom resources: the remediation policy,
// one object per fix request, and approvals made with kubectl.
//
// The CRDs in charts/sophron/crds are generated from these types with
// controller-gen (make generate). Sophron reads and writes them with the
// dynamic client, so no generated deep-copy code is needed.
//
// +groupName=sophron.dev
// +kubebuilder:object:generate=false
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Group, version and resource names.
const (
	Group                = "sophron.dev"
	Version              = "v1alpha1"
	PolicyResource       = "remediationpolicies"
	RemediationResource  = "remediations"
	ApprovalResource     = "remediationapprovals"
	PolicyKind           = "RemediationPolicy"
	RemediationKind      = "Remediation"
	ApprovalKind         = "RemediationApproval"
	PolicyName           = "default" // the only RemediationPolicy Sophron reads
	APIVersion           = Group + "/" + Version
	ApprovalPhaseDone    = "Done"
	ApprovalPhaseRefused = "Refused"
)

// Mode says whether an action may run: auto, approve or never.
// +kubebuilder:validation:Enum=auto;approve;never
type Mode string

// RemediationPolicySpec says which fixes may run, and where.
type RemediationPolicySpec struct {
	// Mode for actions not listed in actions.
	// +kubebuilder:default=approve
	// +optional
	Default Mode `json:"default,omitempty"`
	// Mode per action kind, e.g. rollout-restart: auto.
	// +optional
	Actions map[string]Mode `json:"actions,omitempty"`
	// Namespaces Sophron may change. Empty: none, so every fix is blocked.
	// Sophron also needs its fixer Role in each one (Helm creates it).
	// +optional
	// +listType=set
	Namespaces []string `json:"namespaces,omitempty"`
	// Most replicas a scale-up may reach.
	// +kubebuilder:validation:Minimum=1
	// +optional
	MaxReplicas int32 `json:"maxReplicas,omitempty"`
	// How long a fix may wait for a decision before it expires, e.g. 4h.
	// Empty: fixes never expire.
	// +kubebuilder:validation:Pattern=`^([0-9]+(h|m))+$`
	// +optional
	ApprovalTTL string `json:"approvalTTL,omitempty"`
}

// RemediationPolicyStatus says whether Sophron is using the policy.
type RemediationPolicyStatus struct {
	// True when Sophron uses this spec.
	Active bool `json:"active"`
	// The generation Sophron last read.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
	// Why the policy is not in use, or since when it is.
	// +optional
	Message string `json:"message,omitempty"`
}

// RemediationPolicy is the live fix policy. There is one, named default.
// Editing it changes the next decision; no restart needed.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Cluster,shortName=rpol,categories=sophron
// +kubebuilder:subresource:status
// +kubebuilder:validation:XValidation:rule="self.metadata.name == 'default'",message="Sophron reads one policy, named default"
// +kubebuilder:printcolumn:name="Default",type=string,JSONPath=`.spec.default`
// +kubebuilder:printcolumn:name="Namespaces",type=string,JSONPath=`.spec.namespaces`
// +kubebuilder:printcolumn:name="TTL",type=string,JSONPath=`.spec.approvalTTL`
// +kubebuilder:printcolumn:name="Active",type=boolean,JSONPath=`.status.active`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type RemediationPolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   RemediationPolicySpec   `json:"spec,omitempty"`
	Status RemediationPolicyStatus `json:"status,omitempty"`
}

// RemediationPolicyList is a list of policies.
//
// +kubebuilder:object:root=true
type RemediationPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []RemediationPolicy `json:"items"`
}

// Finding is the problem a fix is for.
type Finding struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	Severity string `json:"severity,omitempty"`
}

// Action is the change a fix makes.
type Action struct {
	Kind         string `json:"kind"`
	Namespace    string `json:"namespace"`
	WorkloadKind string `json:"workloadKind"`
	WorkloadName string `json:"workloadName"`
	// +optional
	Container string `json:"container,omitempty"`
	// +optional
	Value   string `json:"value,omitempty"`
	Summary string `json:"summary"`
}

// RemediationSpec is what Sophron proposed. Only Sophron writes it.
type RemediationSpec struct {
	// The fix's number, as on the dashboard and in Slack.
	ID      int64   `json:"id"`
	Finding Finding `json:"finding"`
	Action  Action  `json:"action"`
	// The policy's mode when proposed.
	Mode string `json:"mode"`
	// The workload's value when proposed; the drift check compares it.
	// +optional
	Observed string `json:"observed,omitempty"`
}

// RemediationStatus is what happened to the fix.
type RemediationStatus struct {
	// pending, approved, denied, applied, failed, verified, obsolete,
	// superseded, blocked or expired.
	Phase       string       `json:"phase"`
	RequestedAt *metav1.Time `json:"requestedAt,omitempty"`
	// +optional
	DecidedBy string `json:"decidedBy,omitempty"`
	// +optional
	DecidedAt *metav1.Time `json:"decidedAt,omitempty"`
	// +optional
	Reason string `json:"reason,omitempty"`
	// +optional
	AppliedAt *metav1.Time `json:"appliedAt,omitempty"`
	// +optional
	Result string `json:"result,omitempty"`
	// +optional
	VerifiedAt *metav1.Time `json:"verifiedAt,omitempty"`
}

// Remediation is one fix request, mirrored from Sophron's database so it
// shows up in kubectl and GitOps tools. Sophron keeps it in sync; approve
// it with a RemediationApproval (kubectl sophron approve).
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=rem,categories=sophron
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="ID",type=integer,JSONPath=`.spec.id`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Action",type=string,JSONPath=`.spec.action.kind`
// +kubebuilder:printcolumn:name="Workload",type=string,JSONPath=`.spec.action.workloadName`
// +kubebuilder:printcolumn:name="Value",type=string,JSONPath=`.spec.action.value`
// +kubebuilder:printcolumn:name="Decided-By",type=string,JSONPath=`.status.decidedBy`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type Remediation struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   RemediationSpec   `json:"spec"`
	Status RemediationStatus `json:"status,omitempty"`
}

// RemediationList is a list of remediations.
//
// +kubebuilder:object:root=true
type RemediationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Remediation `json:"items"`
}

// RemediationApprovalSpec is one person's decision on one fix.
//
// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="an approval can't be changed; create a new one"
type RemediationApprovalSpec struct {
	// The Remediation to decide on, e.g. fix-7.
	// +kubebuilder:validation:Pattern=`^fix-[0-9]+$`
	Remediation string `json:"remediation"`
	// +kubebuilder:validation:Enum=approve;deny
	Decision string `json:"decision"`
	// Who decides. The sophron-approver-identity admission policy refuses
	// the object unless this is the Kubernetes user creating it.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	Approver string `json:"approver"`
	// Why, for the audit log.
	// +kubebuilder:validation:MaxLength=500
	// +optional
	Reason string `json:"reason,omitempty"`
}

// RemediationApprovalStatus is Sophron's answer.
type RemediationApprovalStatus struct {
	// Done or Refused.
	// +optional
	Phase string `json:"phase,omitempty"`
	// +optional
	Message string `json:"message,omitempty"`
	// The fix's status after the decision.
	// +optional
	FixPhase string `json:"fixPhase,omitempty"`
	// +optional
	ProcessedAt *metav1.Time `json:"processedAt,omitempty"`
}

// RemediationApproval approves or denies a Remediation from kubectl. The
// approver's Kubernetes name goes into the audit log as kube:<name>.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=rapp,categories=sophron
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Remediation",type=string,JSONPath=`.spec.remediation`
// +kubebuilder:printcolumn:name="Decision",type=string,JSONPath=`.spec.decision`
// +kubebuilder:printcolumn:name="Approver",type=string,JSONPath=`.spec.approver`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Message",type=string,JSONPath=`.status.message`,priority=1
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type RemediationApproval struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   RemediationApprovalSpec   `json:"spec"`
	Status RemediationApprovalStatus `json:"status,omitempty"`
}

// RemediationApprovalList is a list of approvals.
//
// +kubebuilder:object:root=true
type RemediationApprovalList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []RemediationApproval `json:"items"`
}
