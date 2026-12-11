package operator

import (
	"context"
	"errors"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	v1 "github.com/Shiva-2103/sophron/api/v1alpha1"
	"github.com/Shiva-2103/sophron/internal/fixes"
)

// KubeActor is how a kubectl approver is named in the audit log.
func KubeActor(user string) string { return "kube:" + user }

// handleApproval acts on one RemediationApproval, once. An approval that
// already has a phase is done; looking at it again changes nothing.
func (o *Operator) handleApproval(ctx context.Context, u *unstructured.Unstructured) {
	if phase, _, _ := unstructured.NestedString(u.Object, "status", "phase"); phase != "" {
		return
	}
	var a v1.RemediationApproval
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &a); err != nil {
		o.answer(ctx, u, v1.ApprovalPhaseRefused, "can't read the approval: "+err.Error(), "")
		return
	}
	id, err := IDFromName(a.Spec.Remediation)
	if err != nil {
		o.answer(ctx, u, v1.ApprovalPhaseRefused, err.Error(), "")
		return
	}
	if a.Spec.Approver == "" || (a.Spec.Decision != "approve" && a.Spec.Decision != "deny") {
		o.answer(ctx, u, v1.ApprovalPhaseRefused, "an approval needs an approver and a decision (approve or deny)", "")
		return
	}
	// The name in spec.approver is only trustworthy if the API server
	// checked it against the caller. Without that check, refuse.
	if o.RequireAdmissionPolicy && !o.admissionPolicyReady(ctx) {
		o.answer(ctx, u, v1.ApprovalPhaseRefused, "the "+AdmissionPolicyName+" admission policy is not installed, so the approver's name can't be trusted; approve in the dashboard or Slack", "")
		return
	}
	actor := KubeActor(a.Spec.Approver)
	reason := a.Spec.Reason
	if reason != "" {
		reason += " "
	}
	reason += "(RemediationApproval " + a.Name + ")"

	var r fixes.Request
	if a.Spec.Decision == "approve" {
		r, err = o.Manager.Approve(ctx, id, actor, reason)
	} else {
		r, err = o.Manager.Deny(ctx, id, actor, reason)
	}
	switch {
	case errors.Is(err, fixes.ErrNotPending) && r.DecidedBy == actor:
		// We decided it before but couldn't write this status; finish now.
		o.answer(ctx, u, v1.ApprovalPhaseDone, fmt.Sprintf("fix #%d is %s", id, r.Status), r.Status)
	case err != nil:
		o.answer(ctx, u, v1.ApprovalPhaseRefused, fmt.Sprintf("fix #%d: %v", id, err), r.Status)
	case a.Spec.Decision == "deny":
		o.answer(ctx, u, v1.ApprovalPhaseDone, fmt.Sprintf("fix #%d denied by %s", id, actor), r.Status)
	default:
		o.answer(ctx, u, v1.ApprovalPhaseDone, fmt.Sprintf("fix #%d approved by %s: %s", id, actor, r.Result), r.Status)
	}
	o.log().Info("kubectl decision", "approval", a.Name, "fix", id, "decision", a.Spec.Decision, "by", actor, "error", err)
}

func (o *Operator) answer(ctx context.Context, u *unstructured.Unstructured, phase, msg, fixPhase string) {
	st := v1.RemediationApprovalStatus{Phase: phase, Message: msg, FixPhase: fixPhase, ProcessedAt: mt(time.Now())}
	m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&st)
	if err != nil {
		return
	}
	res := o.Dynamic.Resource(ApprovalGVR).Namespace(u.GetNamespace())
	// Read the latest copy: the informer's may be a little behind.
	cur, err := res.Get(ctx, u.GetName(), metav1.GetOptions{})
	if err != nil {
		if !apierrors.IsNotFound(err) {
			o.log().Warn("could not read the approval", "name", u.GetName(), "error", err)
		}
		return
	}
	cur.Object["status"] = m
	if _, err := res.UpdateStatus(ctx, cur, metav1.UpdateOptions{FieldManager: FieldManager}); err != nil {
		o.log().Warn("could not answer the approval", "name", u.GetName(), "error", err)
	}
}

// CheckAdmissionPolicy reports whether kubectl approvals can be trusted.
func (o *Operator) CheckAdmissionPolicy(ctx context.Context) bool { return o.admissionPolicyReady(ctx) }

// admissionPolicyReady checks, at most once a minute, that the admission
// policy and its binding exist.
func (o *Operator) admissionPolicyReady(ctx context.Context) bool {
	o.mu.Lock()
	if time.Since(o.vapAt) < time.Minute {
		ok := o.vapOK
		o.mu.Unlock()
		return ok
	}
	o.mu.Unlock()
	ok := false
	if o.Kube != nil {
		_, e1 := o.Kube.AdmissionregistrationV1().ValidatingAdmissionPolicies().Get(ctx, AdmissionPolicyName, metav1.GetOptions{})
		_, e2 := o.Kube.AdmissionregistrationV1().ValidatingAdmissionPolicyBindings().Get(ctx, AdmissionPolicyName, metav1.GetOptions{})
		ok = e1 == nil && e2 == nil
	}
	o.mu.Lock()
	o.vapAt, o.vapOK = time.Now(), ok
	o.st.AdmissionOK = ok
	o.mu.Unlock()
	return ok
}
