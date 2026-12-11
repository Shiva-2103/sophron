// Package operator shows Sophron's fixes the Kubernetes way, around the
// existing fixes manager (which stays the brain):
//
//	RemediationPolicy default ──watch──► Manager.SetPolicy   (no restart)
//	SQLite fix_requests ───────sync───► Remediation fix-<id> (kubectl get rem)
//	RemediationApproval ──────watch───► Manager.Approve/Deny as kube:<user>
//
// It uses the dynamic client, so the CRDs are the only contract. Every
// reconcile is safe to run twice: it compares before it writes.
package operator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"

	v1 "github.com/Shiva-2103/sophron/api/v1alpha1"
	"github.com/Shiva-2103/sophron/internal/fixes"
)

// The three resources.
var (
	PolicyGVR      = schema.GroupVersionResource{Group: v1.Group, Version: v1.Version, Resource: v1.PolicyResource}
	RemediationGVR = schema.GroupVersionResource{Group: v1.Group, Version: v1.Version, Resource: v1.RemediationResource}
	ApprovalGVR    = schema.GroupVersionResource{Group: v1.Group, Version: v1.Version, Resource: v1.ApprovalResource}
)

// AdmissionPolicyName is the ValidatingAdmissionPolicy that proves who made a
// RemediationApproval. Without it, a kubectl approval is refused.
const AdmissionPolicyName = "sophron-approver-identity"

// FieldManager is how the operator's writes show up in managedFields.
const FieldManager = "sophron"

// Store is what the operator needs from the database.
type Store interface {
	fixes.Store
	RestoreFix(ctx context.Context, r fixes.Request) error
}

// Operator runs the three loops. Create it with the fields set, then Run.
type Operator struct {
	Dynamic   dynamic.Interface
	Kube      kubernetes.Interface // for the admission policy check; may be nil in tests
	Namespace string               // where Remediations and approvals live
	Manager   *fixes.Manager
	Store     Store
	// The policy from the file (Helm values): used when no RemediationPolicy exists.
	FilePolicy fixes.Policy
	Log        *slog.Logger
	// Keep this many most recent fixes as Remediation objects (default 200).
	Keep int
	// Refuse kubectl approvals unless the admission policy is installed.
	// Only tests turn it off.
	RequireAdmissionPolicy bool

	changed chan struct{}
	mu      sync.Mutex
	st      Status
	vapAt   time.Time
	vapOK   bool
}

// Status is what the Setup page shows.
type Status struct {
	Running       bool      `json:"running"`
	Message       string    `json:"message"`
	PolicySource  string    `json:"policySource"` // "RemediationPolicy default" or "file"
	PolicyError   string    `json:"policyError,omitempty"`
	PolicyChanged time.Time `json:"policyChanged,omitzero"`
	LastSync      time.Time `json:"lastSync,omitzero"`
	SyncError     string    `json:"syncError,omitempty"`
	AdmissionOK   bool      `json:"admissionPolicy"`
	Restored      int       `json:"restored,omitempty"`
}

// Status returns the current state.
func (o *Operator) Status() Status {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.st
}

func (o *Operator) set(fn func(*Status)) {
	o.mu.Lock()
	fn(&o.st)
	o.mu.Unlock()
}

// Changed asks for a sync soon. Cheap; call it after any fix changes.
func (o *Operator) Changed() {
	if o.changed == nil {
		return
	}
	select {
	case o.changed <- struct{}{}:
	default: // a sync is already queued
	}
}

func (o *Operator) log() *slog.Logger {
	if o.Log != nil {
		return o.Log
	}
	return slog.New(slog.DiscardHandler)
}

// ErrNoCRDs means the custom resources are not installed.
var ErrNoCRDs = errors.New("the sophron.dev custom resources are not installed")

// Installed reports whether the CRDs exist.
func (o *Operator) Installed(ctx context.Context) error {
	_, err := o.Dynamic.Resource(PolicyGVR).List(ctx, metav1.ListOptions{Limit: 1})
	if apierrors.IsNotFound(err) {
		return ErrNoCRDs
	}
	return err
}

// Run starts the loops and blocks until ctx ends. If the CRDs are missing it
// logs once and returns nil: Sophron keeps working with the file policy.
func (o *Operator) Run(ctx context.Context) error {
	if o.changed == nil {
		o.changed = make(chan struct{}, 1)
	}
	if o.Keep <= 0 {
		o.Keep = 200
	}
	if err := o.Installed(ctx); err != nil {
		o.set(func(s *Status) { s.Message, s.PolicySource = "off: "+err.Error(), "file" })
		o.log().Warn("operator off", "reason", err)
		return nil
	}
	if n, err := o.Restore(ctx); err != nil {
		o.log().Warn("could not restore fixes from Remediation objects", "error", err)
	} else if n > 0 {
		o.set(func(s *Status) { s.Restored = n })
	}

	cluster := dynamicinformer.NewDynamicSharedInformerFactory(o.Dynamic, 10*time.Minute)
	local := dynamicinformer.NewFilteredDynamicSharedInformerFactory(o.Dynamic, 10*time.Minute, o.Namespace, nil)
	pol := cluster.ForResource(PolicyGVR).Informer()
	rem := local.ForResource(RemediationGVR)
	app := local.ForResource(ApprovalGVR).Informer()

	approvals := make(chan *unstructured.Unstructured, 64)
	queue := func(obj any) {
		if u, ok := obj.(*unstructured.Unstructured); ok {
			select {
			case approvals <- u:
			default:
				o.log().Warn("approval queue full; it will be picked up on the next resync", "name", u.GetName())
			}
		}
	}
	if _, err := pol.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    func(obj any) { o.onPolicy(ctx, obj) },
		UpdateFunc: func(_, obj any) { o.onPolicy(ctx, obj) },
		DeleteFunc: func(obj any) { o.onPolicyDeleted(ctx, obj) },
	}); err != nil {
		return err
	}
	if _, err := app.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    queue,
		UpdateFunc: func(_, obj any) { queue(obj) },
	}); err != nil {
		return err
	}
	_ = rem.Informer() // register before Start, so the factory runs it
	cluster.Start(ctx.Done())
	local.Start(ctx.Done())
	for gvr, ok := range cluster.WaitForCacheSync(ctx.Done()) {
		if !ok {
			return fmt.Errorf("cache for %s did not sync", gvr.Resource)
		}
	}
	for gvr, ok := range local.WaitForCacheSync(ctx.Done()) {
		if !ok {
			return fmt.Errorf("cache for %s did not sync", gvr.Resource)
		}
	}
	if len(pol.GetStore().List()) == 0 {
		o.useFilePolicy(ctx, "no RemediationPolicy named default")
	}
	o.set(func(s *Status) { s.Running, s.Message = true, "watching policy, approvals and fixes in "+o.Namespace })
	o.log().Info("operator on", "namespace", o.Namespace)

	lister := rem.Lister()
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	o.Changed()
	for {
		select {
		case <-ctx.Done():
			return nil
		case u := <-approvals:
			o.handleApproval(ctx, u)
			o.Changed()
		case <-o.changed:
			o.sync(ctx, lister)
		case <-tick.C:
			o.sync(ctx, lister)
		}
	}
}

// NotifyingStore tells the operator when a fix is written, so its
// Remediation object follows within a moment.
type NotifyingStore struct {
	fixes.Store
	OnChange func()
}

// InsertFix stores and notifies.
func (n NotifyingStore) InsertFix(ctx context.Context, r fixes.Request) (int64, error) {
	id, err := n.Store.InsertFix(ctx, r)
	if err == nil && n.OnChange != nil {
		n.OnChange()
	}
	return id, err
}

// UpdateFix stores and notifies.
func (n NotifyingStore) UpdateFix(ctx context.Context, r fixes.Request) error {
	err := n.Store.UpdateFix(ctx, r)
	if err == nil && n.OnChange != nil {
		n.OnChange()
	}
	return err
}

func (o *Operator) audit(ctx context.Context, actor, event, target, detail string) {
	if err := o.Store.AppendAudit(ctx, fixes.AuditEntry{At: time.Now().UTC(), Actor: actor, Event: event, Target: target, Detail: detail}); err != nil {
		o.log().Error("audit write failed", "event", event, "error", err)
	}
}
