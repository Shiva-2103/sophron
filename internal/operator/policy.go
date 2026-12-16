package operator

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/cache"

	v1 "github.com/Shiva-2103/sophron/api/v1alpha1"
	"github.com/Shiva-2103/sophron/internal/fixes"
)

// PolicyFromSpec turns the custom resource into the manager's policy.
func PolicyFromSpec(s v1.RemediationPolicySpec) fixes.Policy {
	p := fixes.Policy{Default: string(s.Default), Namespaces: slices.Clone(s.Namespaces), MaxReplicas: s.MaxReplicas, ApprovalTTL: s.ApprovalTTL}
	if p.Default == "" {
		p.Default = fixes.ModeApprove
	}
	if len(s.Actions) > 0 {
		p.Actions = map[string]string{}
		for k, m := range s.Actions {
			p.Actions[k] = string(m)
		}
	}
	return p
}

func (o *Operator) onPolicy(ctx context.Context, obj any) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok || u.GetName() != v1.PolicyName {
		return
	}
	var rp v1.RemediationPolicy
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &rp); err != nil {
		o.policyRefused(ctx, u, "can't read the policy: "+err.Error())
		return
	}
	p := PolicyFromSpec(rp.Spec)
	if err := p.Validate(); err != nil {
		o.policyRefused(ctx, u, err.Error()+"; still using the previous policy")
		return
	}
	old := o.Manager.CurrentPolicy()
	if !reflect.DeepEqual(old, p) {
		o.Manager.SetPolicy(p)
		by := lastManager(u)
		o.audit(ctx, "kube"+by, "policy.changed", "remediationpolicy/"+v1.PolicyName, fmt.Sprintf("%s → %s", Describe(old), Describe(p)))
		o.log().Info("policy changed", "from", Describe(old), "to", Describe(p), "by", strings.TrimPrefix(by, ":"))
		o.set(func(s *Status) { s.PolicyChanged = time.Now().UTC() })
	}
	o.set(func(s *Status) { s.PolicySource, s.PolicyError = "RemediationPolicy default", "" })
	o.policyStatus(ctx, u, v1.RemediationPolicyStatus{Active: true, ObservedGeneration: u.GetGeneration(), Message: "in use"})
}

func (o *Operator) onPolicyDeleted(ctx context.Context, obj any) {
	if t, ok := obj.(cache.DeletedFinalStateUnknown); ok {
		obj = t.Obj
	}
	if u, ok := obj.(*unstructured.Unstructured); ok && u.GetName() != v1.PolicyName {
		return
	}
	o.useFilePolicy(ctx, "the RemediationPolicy was deleted")
}

// useFilePolicy goes back to the policy from Helm values.
func (o *Operator) useFilePolicy(ctx context.Context, why string) {
	old := o.Manager.CurrentPolicy()
	if !reflect.DeepEqual(old, o.FilePolicy) {
		o.Manager.SetPolicy(o.FilePolicy)
		o.audit(ctx, "sophron", "policy.changed", "remediationpolicy/"+v1.PolicyName, why+"; using the policy file: "+Describe(o.FilePolicy))
		o.set(func(s *Status) { s.PolicyChanged = time.Now().UTC() })
	}
	o.set(func(s *Status) { s.PolicySource, s.PolicyError = "file ("+why+")", "" })
}

func (o *Operator) policyRefused(ctx context.Context, u *unstructured.Unstructured, msg string) {
	o.log().Warn("policy not used", "reason", msg)
	o.set(func(s *Status) { s.PolicyError = msg })
	o.policyStatus(ctx, u, v1.RemediationPolicyStatus{Active: false, ObservedGeneration: u.GetGeneration(), Message: msg})
}

// policyStatus writes the status only when it changes.
func (o *Operator) policyStatus(ctx context.Context, u *unstructured.Unstructured, st v1.RemediationPolicyStatus) {
	want, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&st)
	if err != nil {
		return
	}
	have, _, _ := unstructured.NestedMap(u.Object, "status")
	if reflect.DeepEqual(normal(have), normal(want)) {
		return
	}
	c := u.DeepCopy()
	c.Object["status"] = want
	if _, err := o.Dynamic.Resource(PolicyGVR).UpdateStatus(ctx, c, metav1.UpdateOptions{FieldManager: FieldManager}); err != nil {
		o.log().Warn("could not update the policy status", "error", err)
	}
}

// lastManager names the tool that last changed the spec (managedFields),
// e.g. ":kubectl-edit". Kubernetes doesn't store the person.
func lastManager(u *unstructured.Unstructured) string {
	var last metav1.ManagedFieldsEntry
	for _, m := range u.GetManagedFields() {
		if m.Subresource == "" && (last.Time == nil || (m.Time != nil && m.Time.After(last.Time.Time))) {
			last = m
		}
	}
	if last.Manager == "" {
		return ""
	}
	return ":" + last.Manager
}

// Describe is a one-line summary of a policy, for logs and the audit log.
func Describe(p fixes.Policy) string {
	var b strings.Builder
	fmt.Fprintf(&b, "default %s, namespaces [%s]", p.Default, strings.Join(p.Namespaces, " "))
	if len(p.Actions) > 0 {
		keys := make([]string, 0, len(p.Actions))
		for k := range p.Actions {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = k + ": " + p.Actions[k]
		}
		fmt.Fprintf(&b, ", %s", strings.Join(parts, ", "))
	}
	if p.MaxReplicas > 0 {
		fmt.Fprintf(&b, ", max %d replicas", p.MaxReplicas)
	}
	if p.ApprovalTTL != "" {
		fmt.Fprintf(&b, ", fixes expire after %s", p.ApprovalTTL)
	}
	return b.String()
}

// normal makes maps from the API server and from ToUnstructured compare
// equal: numbers become float64, nils and empty strings drop out.
func normal(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		switch x := v.(type) {
		case nil:
			continue
		case string:
			if x == "" {
				continue
			}
			out[k] = x
		case int64:
			if x == 0 {
				continue
			}
			out[k] = float64(x)
		case int:
			if x == 0 {
				continue
			}
			out[k] = float64(x)
		case int32:
			if x == 0 {
				continue
			}
			out[k] = float64(x)
		case float64:
			if x == 0 {
				continue
			}
			out[k] = x
		case bool:
			out[k] = x
		case map[string]any:
			out[k] = normal(x)
		default:
			out[k] = x
		}
	}
	return out
}
