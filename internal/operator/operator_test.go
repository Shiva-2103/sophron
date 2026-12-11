package operator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/tools/cache"

	v1 "github.com/Shiva-2103/sophron/api/v1alpha1"
	"github.com/Shiva-2103/sophron/internal/fixes"
	"github.com/Shiva-2103/sophron/internal/rules"
	"github.com/Shiva-2103/sophron/internal/store"
)

type applier struct{ applied []rules.Action }

func (a *applier) Apply(_ context.Context, x rules.Action) (string, error) {
	a.applied = append(a.applied, x)
	return "memory limit set to " + x.Value, nil
}

type env struct {
	op  *Operator
	db  *store.Store
	dyn *dynamicfake.FakeDynamicClient
	ap  *applier
}

func newEnv(t *testing.T, objs ...runtime.Object) env {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		PolicyGVR: "RemediationPolicyList", RemediationGVR: "RemediationList", ApprovalGVR: "RemediationApprovalList",
	}, objs...)
	ap := &applier{}
	file := fixes.Policy{Default: fixes.ModeApprove, Namespaces: []string{"llm"}}
	m := &fixes.Manager{Store: db, Policy: file, Applier: ap}
	return env{op: &Operator{Dynamic: dyn, Namespace: "sophron", Manager: m, Store: db, FilePolicy: file, Keep: 200}, db: db, dyn: dyn, ap: ap}
}

func obj(t *testing.T, x any) *unstructured.Unstructured {
	t.Helper()
	m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(x)
	if err != nil {
		t.Fatal(err)
	}
	return &unstructured.Unstructured{Object: m}
}

func policy(spec v1.RemediationPolicySpec) v1.RemediationPolicy {
	return v1.RemediationPolicy{TypeMeta: metav1.TypeMeta{APIVersion: v1.APIVersion, Kind: v1.PolicyKind},
		ObjectMeta: metav1.ObjectMeta{Name: v1.PolicyName, Generation: 2}, Spec: spec}
}

// lister builds an informer-style cache from what the fake client holds now.
func (e env) lister(t *testing.T) cache.GenericLister {
	t.Helper()
	idx := cache.NewIndexer(cache.MetaNamespaceKeyFunc, cache.Indexers{cache.NamespaceIndex: cache.MetaNamespaceIndexFunc})
	list, err := e.dyn.Resource(RemediationGVR).Namespace("sophron").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range list.Items {
		_ = idx.Add(&list.Items[i])
	}
	return cache.NewGenericLister(idx, RemediationGVR.GroupResource())
}

func oom(id int64) rules.Finding {
	return rules.Finding{ID: id, Key: "oom-killed/llm/llm-server", Title: "llm/llm-server is being killed", Severity: rules.Critical,
		Fix: rules.Fix{Action: &rules.Action{Kind: rules.ActionSetMemoryLimit, Namespace: "llm", WorkloadKind: "Deployment",
			WorkloadName: "llm-server", Container: "llama-server", Value: "768Mi", Summary: "Raise the memory limit to 768Mi"}}}
}

func writes(d *dynamicfake.FakeDynamicClient) int {
	n := 0
	for _, a := range d.Actions() {
		if v := a.GetVerb(); v == "create" || v == "update" || v == "delete" {
			n++
		}
	}
	return n
}

func TestPolicyFromTheCustomResource(t *testing.T) {
	ctx := context.Background()
	p := policy(v1.RemediationPolicySpec{Default: "never", Namespaces: []string{"llm", "chat"}, MaxReplicas: 3,
		Actions: map[string]v1.Mode{"rollout-restart": "auto"}, ApprovalTTL: "4h"})
	e := newEnv(t, obj(t, &p))
	u, _ := e.dyn.Resource(PolicyGVR).Get(ctx, v1.PolicyName, metav1.GetOptions{})
	e.op.onPolicy(ctx, u)

	got := e.op.Manager.CurrentPolicy()
	if got.Default != "never" || len(got.Namespaces) != 2 || got.MaxReplicas != 3 || got.Actions["rollout-restart"] != "auto" || got.TTL() != 4*time.Hour {
		t.Fatalf("policy not taken from the resource: %+v", got)
	}
	u, _ = e.dyn.Resource(PolicyGVR).Get(ctx, v1.PolicyName, metav1.GetOptions{})
	if active, _, _ := unstructured.NestedBool(u.Object, "status", "active"); !active {
		t.Errorf("status should say active: %v", u.Object["status"])
	}
	if s := e.op.Status(); s.PolicySource != "RemediationPolicy default" {
		t.Errorf("source: %+v", s)
	}
	log, _ := e.db.Audit(ctx, 10)
	if len(log) != 1 || log[0].Event != "policy.changed" || !strings.Contains(log[0].Detail, "default never") {
		t.Errorf("a policy change is audited: %+v", log)
	}

	// The same object again (a resync) changes nothing and audits nothing.
	before := writes(e.dyn)
	u, _ = e.dyn.Resource(PolicyGVR).Get(ctx, v1.PolicyName, metav1.GetOptions{})
	e.op.onPolicy(ctx, u)
	if log, _ := e.db.Audit(ctx, 10); len(log) != 1 || writes(e.dyn) != before {
		t.Errorf("a resync must be a no-op: %d audit lines, %d writes", len(log), writes(e.dyn)-before)
	}

	// A bad edit is refused and the last good policy stays.
	bad := policy(v1.RemediationPolicySpec{Default: "approve", ApprovalTTL: "10s"})
	e.op.onPolicy(ctx, obj(t, &bad))
	if e.op.Manager.CurrentPolicy().Default != "never" || e.op.Status().PolicyError == "" {
		t.Errorf("an invalid policy must not be used: %+v", e.op.Status())
	}

	// Deleting it goes back to the file.
	e.op.onPolicyDeleted(ctx, u)
	if e.op.Manager.CurrentPolicy().Default != fixes.ModeApprove || !strings.HasPrefix(e.op.Status().PolicySource, "file") {
		t.Errorf("deleted policy should fall back to the file: %+v", e.op.Status())
	}
}

func TestRemediationsFollowTheDatabase(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	m := e.op.Manager
	if err := m.Notify(ctx, rules.Event{Type: rules.EventOpened, Finding: oom(1)}); err != nil {
		t.Fatal(err)
	}
	if err := e.op.syncOnce(ctx, e.lister(t)); err != nil {
		t.Fatal(err)
	}
	u, err := e.dyn.Resource(RemediationGVR).Namespace("sophron").Get(ctx, "fix-1", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if ph, _, _ := unstructured.NestedString(u.Object, "status", "phase"); ph != "pending" {
		t.Errorf("phase %q", ph)
	}
	if v, _, _ := unstructured.NestedString(u.Object, "spec", "action", "value"); v != "768Mi" {
		t.Errorf("value %q", v)
	}

	// Nothing changed: a second pass writes nothing.
	before := writes(e.dyn)
	if err := e.op.syncOnce(ctx, e.lister(t)); err != nil {
		t.Fatal(err)
	}
	if writes(e.dyn) != before {
		t.Errorf("an idle sync wrote %d times", writes(e.dyn)-before)
	}

	// Approve: the status follows.
	if _, err := m.Approve(ctx, 1, "admin", "ok"); err != nil {
		t.Fatal(err)
	}
	if err := e.op.syncOnce(ctx, e.lister(t)); err != nil {
		t.Fatal(err)
	}
	u, _ = e.dyn.Resource(RemediationGVR).Namespace("sophron").Get(ctx, "fix-1", metav1.GetOptions{})
	if ph, _, _ := unstructured.NestedString(u.Object, "status", "phase"); ph != "applied" {
		t.Errorf("phase after approve %q", ph)
	}
	if by, _, _ := unstructured.NestedString(u.Object, "status", "decidedBy"); by != "admin" {
		t.Errorf("decidedBy %q", by)
	}

	// Someone edits the spec by hand: Sophron puts it back.
	_ = unstructured.SetNestedField(u.Object, "64Gi", "spec", "action", "value")
	if _, err := e.dyn.Resource(RemediationGVR).Namespace("sophron").Update(ctx, u, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	_ = e.op.syncOnce(ctx, e.lister(t))
	u, _ = e.dyn.Resource(RemediationGVR).Namespace("sophron").Get(ctx, "fix-1", metav1.GetOptions{})
	if v, _, _ := unstructured.NestedString(u.Object, "spec", "action", "value"); v != "768Mi" {
		t.Errorf("hand-edited spec should be put back, got %q", v)
	}
}

func approval(name, rem, decision, approver string) *unstructured.Unstructured {
	a := v1.RemediationApproval{TypeMeta: metav1.TypeMeta{APIVersion: v1.APIVersion, Kind: v1.ApprovalKind},
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "sophron"},
		Spec:       v1.RemediationApprovalSpec{Remediation: rem, Decision: decision, Approver: approver, Reason: "checked the graph"}}
	m, _ := runtime.DefaultUnstructuredConverter.ToUnstructured(&a)
	return &unstructured.Unstructured{Object: m}
}

func TestApproveFromKubectl(t *testing.T) {
	ctx := context.Background()
	a := approval("approve-1-x", "fix-1", "approve", "shiva@example.com")
	e := newEnv(t, a)
	if err := e.op.Manager.Notify(ctx, rules.Event{Type: rules.EventOpened, Finding: oom(1)}); err != nil {
		t.Fatal(err)
	}
	e.op.handleApproval(ctx, a)
	r, _ := e.db.Fix(ctx, 1)
	if r.Status != fixes.StatusApplied || r.DecidedBy != "kube:shiva@example.com" || !strings.Contains(r.Reason, "RemediationApproval approve-1-x") {
		t.Fatalf("fix after kubectl approval: %+v", r)
	}
	u, _ := e.dyn.Resource(ApprovalGVR).Namespace("sophron").Get(ctx, "approve-1-x", metav1.GetOptions{})
	ph, _, _ := unstructured.NestedString(u.Object, "status", "phase")
	fp, _, _ := unstructured.NestedString(u.Object, "status", "fixPhase")
	if ph != v1.ApprovalPhaseDone || fp != "applied" {
		t.Errorf("approval status: %v", u.Object["status"])
	}
	// Seen again (resync): already answered, nothing happens.
	e.op.handleApproval(ctx, u)
	if len(e.ap.applied) != 1 {
		t.Errorf("applied %d times", len(e.ap.applied))
	}
}

func TestKubectlApprovalsNeedTheAdmissionPolicy(t *testing.T) {
	ctx := context.Background()
	a := approval("approve-1-y", "fix-1", "approve", "mallory")
	e := newEnv(t, a)
	e.op.RequireAdmissionPolicy = true
	e.op.Kube = kubefake.NewClientset() // no admission policy installed
	_ = e.op.Manager.Notify(ctx, rules.Event{Type: rules.EventOpened, Finding: oom(1)})
	e.op.handleApproval(ctx, a)
	if len(e.ap.applied) != 0 {
		t.Fatal("without the admission policy a kubectl approval must not apply anything")
	}
	u, _ := e.dyn.Resource(ApprovalGVR).Namespace("sophron").Get(ctx, "approve-1-y", metav1.GetOptions{})
	if msg, _, _ := unstructured.NestedString(u.Object, "status", "message"); !strings.Contains(msg, AdmissionPolicyName) {
		t.Errorf("refusal should name the policy: %q", msg)
	}

	// With the policy and its binding in place, the same request works.
	b := approval("approve-1-z", "fix-1", "approve", "shiva")
	e.op.Kube = kubefake.NewClientset(
		&admissionv1.ValidatingAdmissionPolicy{ObjectMeta: metav1.ObjectMeta{Name: AdmissionPolicyName}},
		&admissionv1.ValidatingAdmissionPolicyBinding{ObjectMeta: metav1.ObjectMeta{Name: AdmissionPolicyName}})
	e.op.vapAt = time.Time{}
	if _, err := e.dyn.Resource(ApprovalGVR).Namespace("sophron").Create(ctx, b, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	e.op.handleApproval(ctx, b)
	if len(e.ap.applied) != 1 || !e.op.Status().AdmissionOK {
		t.Errorf("with the admission policy the approval should apply: %d", len(e.ap.applied))
	}
}

func TestBadApprovalsAreRefused(t *testing.T) {
	ctx := context.Background()
	for _, a := range []*unstructured.Unstructured{
		approval("a1", "fix-zero", "approve", "shiva"), // not a fix name
		approval("a2", "fix-99", "approve", "shiva"),   // no such fix
		approval("a3", "fix-1", "maybe", "shiva"),      // bad decision
		approval("a4", "fix-1", "approve", ""),         // no approver
	} {
		e := newEnv(t, a)
		_ = e.op.Manager.Notify(ctx, rules.Event{Type: rules.EventOpened, Finding: oom(1)})
		e.op.handleApproval(ctx, a)
		u, _ := e.dyn.Resource(ApprovalGVR).Namespace("sophron").Get(ctx, a.GetName(), metav1.GetOptions{})
		if ph, _, _ := unstructured.NestedString(u.Object, "status", "phase"); ph != v1.ApprovalPhaseRefused || len(e.ap.applied) != 0 {
			t.Errorf("%s: phase %q, applied %d", a.GetName(), ph, len(e.ap.applied))
		}
	}
}

func TestRestoreHistoryIntoAnEmptyDatabase(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	verified := fixes.Request{ID: 3, FindingID: 9, FindingKey: "k", Title: "old", Action: *oom(1).Fix.Action, Mode: "approve",
		Status: fixes.StatusVerified, RequestedAt: now.Add(-time.Hour), DecidedBy: "slack:shiva", DecidedAt: now.Add(-50 * time.Minute)}
	pending := fixes.Request{ID: 4, FindingID: 9, FindingKey: "k", Title: "waiting", Action: *oom(1).Fix.Action, Mode: "approve",
		Status: fixes.StatusPending, RequestedAt: now.Add(-time.Minute)}
	r1, r2 := ToRemediation(verified, "sophron"), ToRemediation(pending, "sophron")
	e := newEnv(t, obj(t, &r1), obj(t, &r2))
	n, err := e.op.Restore(ctx)
	if err != nil || n != 2 {
		t.Fatalf("restored %d: %v", n, err)
	}
	got, _ := e.db.Fix(ctx, 3)
	if got.Status != fixes.StatusVerified || got.DecidedBy != "slack:shiva" || got.FindingID != 0 {
		t.Errorf("history: %+v", got)
	}
	got, _ = e.db.Fix(ctx, 4)
	if got.Status != fixes.StatusObsolete || !strings.Contains(got.Result, "restarted") {
		t.Errorf("a waiting fix comes back obsolete: %+v", got)
	}
	// New fixes continue after the restored numbers, so names never clash.
	_ = e.op.Manager.Notify(ctx, rules.Event{Type: rules.EventOpened, Finding: oom(1)})
	all, _ := e.db.Fixes(ctx, fixes.StatusPending, 5)
	if len(all) != 1 || all[0].ID != 5 {
		t.Errorf("next fix id: %+v", all)
	}
	// A database with fixes is never touched.
	if n, _ := e.op.Restore(ctx); n != 0 {
		t.Errorf("restore into a non-empty database: %d", n)
	}
}

func TestNames(t *testing.T) {
	if Name(7) != "fix-7" {
		t.Error(Name(7))
	}
	for in, want := range map[string]int64{"fix-7": 7, "7": 7} {
		if got, err := IDFromName(in); err != nil || got != want {
			t.Errorf("%s: %d %v", in, got, err)
		}
	}
	for _, bad := range []string{"fix-", "fix-0", "fix--1", "seven", ""} {
		if _, err := IDFromName(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
	if d := Describe(fixes.Policy{Default: "approve", Namespaces: []string{"llm"}, Actions: map[string]string{"scale-up": "never"}, ApprovalTTL: "4h"}); d != "default approve, namespaces [llm], scale-up: never, fixes expire after 4h" {
		t.Error(d)
	}
}
