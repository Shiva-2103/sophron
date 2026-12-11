package operator

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/cache"

	v1 "github.com/Shiva-2103/sophron/api/v1alpha1"
	"github.com/Shiva-2103/sophron/internal/fixes"
	"github.com/Shiva-2103/sophron/internal/rules"
)

// Name is the Remediation object's name for a fix.
func Name(id int64) string { return "fix-" + strconv.FormatInt(id, 10) }

// IDFromName reads the fix number from "fix-7" (or "7").
func IDFromName(name string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimPrefix(name, "fix-"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%q is not a fix (want fix-<number>)", name)
	}
	return id, nil
}

func mt(t time.Time) *metav1.Time {
	if t.IsZero() {
		return nil
	}
	m := metav1.NewTime(t.UTC().Truncate(time.Second))
	return &m
}

func tm(t *metav1.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.UTC()
}

// ToRemediation is the object for one fix request.
func ToRemediation(r fixes.Request, ns string) v1.Remediation {
	return v1.Remediation{
		TypeMeta: metav1.TypeMeta{APIVersion: v1.APIVersion, Kind: v1.RemediationKind},
		ObjectMeta: metav1.ObjectMeta{Name: Name(r.ID), Namespace: ns, Labels: map[string]string{
			"app.kubernetes.io/managed-by": "sophron",
			"sophron.dev/action":           r.Action.Kind,
			"sophron.dev/target-namespace": r.Action.Namespace,
		}},
		Spec: v1.RemediationSpec{
			ID:       r.ID,
			Finding:  v1.Finding{Key: r.FindingKey, Title: r.Title, Severity: r.Severity},
			Action:   v1.Action{Kind: r.Action.Kind, Namespace: r.Action.Namespace, WorkloadKind: r.Action.WorkloadKind, WorkloadName: r.Action.WorkloadName, Container: r.Action.Container, Value: r.Action.Value, Summary: r.Action.Summary},
			Mode:     r.Mode,
			Observed: r.Observed,
		},
		Status: v1.RemediationStatus{
			Phase: r.Status, RequestedAt: mt(r.RequestedAt), DecidedBy: r.DecidedBy, DecidedAt: mt(r.DecidedAt),
			Reason: r.Reason, AppliedAt: mt(r.AppliedAt), Result: r.Result, VerifiedAt: mt(r.VerifiedAt),
		},
	}
}

// FromRemediation turns an object back into a fix request.
func FromRemediation(x v1.Remediation) fixes.Request {
	a := x.Spec.Action
	return fixes.Request{
		ID: x.Spec.ID, FindingKey: x.Spec.Finding.Key, Title: x.Spec.Finding.Title, Severity: x.Spec.Finding.Severity,
		Action: rules.Action{Kind: a.Kind, Namespace: a.Namespace, WorkloadKind: a.WorkloadKind, WorkloadName: a.WorkloadName, Container: a.Container, Value: a.Value, Summary: a.Summary},
		Mode:   x.Spec.Mode, Observed: x.Spec.Observed, Status: x.Status.Phase,
		RequestedAt: tm(x.Status.RequestedAt), DecidedBy: x.Status.DecidedBy, DecidedAt: tm(x.Status.DecidedAt), Reason: x.Status.Reason,
		AppliedAt: tm(x.Status.AppliedAt), Result: x.Status.Result, VerifiedAt: tm(x.Status.VerifiedAt),
	}
}

func toU(r v1.Remediation) (*unstructured.Unstructured, error) {
	m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&r)
	if err != nil {
		return nil, err
	}
	return &unstructured.Unstructured{Object: m}, nil
}

// sync makes the Remediation objects match the newest fixes in the
// database. It only writes what differs, so running it twice is harmless.
func (o *Operator) sync(ctx context.Context, lister cache.GenericLister) {
	err := o.syncOnce(ctx, lister)
	o.set(func(s *Status) {
		s.LastSync = time.Now().UTC()
		s.SyncError = ""
		if err != nil {
			s.SyncError = err.Error()
		}
	})
	if err != nil {
		o.log().Warn("remediation sync failed", "error", err)
	}
}

func (o *Operator) syncOnce(ctx context.Context, lister cache.GenericLister) error {
	reqs, err := o.Store.Fixes(ctx, "", o.Keep)
	if err != nil {
		return err
	}
	res := o.Dynamic.Resource(RemediationGVR).Namespace(o.Namespace)
	opts := metav1.UpdateOptions{FieldManager: FieldManager}
	var errs []string
	oldest := int64(0)
	for _, r := range reqs {
		if oldest == 0 || r.ID < oldest {
			oldest = r.ID
		}
		want, err := toU(ToRemediation(r, o.Namespace))
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		obj, err := lister.ByNamespace(o.Namespace).Get(Name(r.ID))
		if apierrors.IsNotFound(err) {
			created, err := res.Create(ctx, want, metav1.CreateOptions{FieldManager: FieldManager})
			if err != nil && !apierrors.IsAlreadyExists(err) {
				errs = append(errs, fmt.Sprintf("create %s: %v", Name(r.ID), err))
				continue
			}
			if created == nil {
				continue // someone else made it; the next pass fills in the status
			}
			created.Object["status"] = want.Object["status"]
			if _, err := res.UpdateStatus(ctx, created, opts); err != nil {
				errs = append(errs, fmt.Sprintf("status %s: %v", Name(r.ID), err))
			}
			continue
		}
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		have, ok := obj.(*unstructured.Unstructured)
		if !ok {
			continue
		}
		cur := have.DeepCopy()
		hs, _, _ := unstructured.NestedMap(cur.Object, "spec")
		ws, _, _ := unstructured.NestedMap(want.Object, "spec")
		if !reflect.DeepEqual(normal(hs), normal(ws)) {
			// Only Sophron writes the spec; put it back if someone edited it.
			cur.Object["spec"] = ws
			if cur, err = res.Update(ctx, cur, opts); err != nil {
				errs = append(errs, fmt.Sprintf("update %s: %v", Name(r.ID), err))
				continue
			}
		}
		hst, _, _ := unstructured.NestedMap(cur.Object, "status")
		wst, _, _ := unstructured.NestedMap(want.Object, "status")
		if !reflect.DeepEqual(normal(hst), normal(wst)) {
			cur.Object["status"] = wst
			if _, err := res.UpdateStatus(ctx, cur, opts); err != nil {
				errs = append(errs, fmt.Sprintf("status %s: %v", Name(r.ID), err))
			}
		}
	}
	// Drop objects for fixes older than the ones kept, so the list stays short.
	if len(reqs) >= o.Keep && oldest > 0 {
		all, _ := lister.ByNamespace(o.Namespace).List(labels.Everything())
		for _, obj := range all {
			u, ok := obj.(*unstructured.Unstructured)
			if !ok {
				continue
			}
			if id, err := IDFromName(u.GetName()); err == nil && id < oldest {
				if err := res.Delete(ctx, u.GetName(), metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
					errs = append(errs, err.Error())
				}
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d problems, first: %s", len(errs), errs[0])
	}
	return nil
}

// Restore fills an empty database from the Remediation objects, so fix
// history survives losing the pod's volume. A fix that was still waiting
// can't be trusted after that (its finding is gone), so it comes back as
// obsolete with a note; Sophron proposes it again if the problem remains.
func (o *Operator) Restore(ctx context.Context) (int, error) {
	have, err := o.Store.Fixes(ctx, "", 1)
	if err != nil || len(have) > 0 {
		return 0, err
	}
	list, err := o.Dynamic.Resource(RemediationGVR).Namespace(o.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return 0, err
	}
	n := 0
	for i := range list.Items {
		var x v1.Remediation
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(list.Items[i].Object, &x); err != nil || x.Spec.ID <= 0 {
			continue
		}
		r := FromRemediation(x)
		r.FindingID = 0 // finding numbers start again in a new database
		if r.Status == fixes.StatusPending || r.Status == fixes.StatusApproved {
			r.Status = fixes.StatusObsolete
			r.Result = "Sophron restarted without its database before this fix was applied; it will be proposed again if the problem is still there"
		}
		if err := o.Store.RestoreFix(ctx, r); err != nil {
			return n, err
		}
		n++
	}
	if n > 0 {
		o.audit(ctx, "sophron", "fixes.restored", "remediations/"+o.Namespace,
			fmt.Sprintf("the database was empty; %d fixes restored from Remediation objects (the audit log starts again here)", n))
		o.log().Info("restored fix history from Remediation objects", "count", n)
	}
	return n, nil
}
