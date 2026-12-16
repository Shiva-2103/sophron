// kubectl-sophron lists, approves and denies Sophron's fixes from the
// terminal. Put it on your PATH and kubectl finds it:
//
//	kubectl sophron fixes             # what is waiting
//	kubectl sophron approve 7 --reason "checked the graph"
//	kubectl sophron deny 7 --reason "not during the demo"
//	kubectl sophron policy            # the live RemediationPolicy
//	kubectl sophron whoami            # the name your approvals carry
//
// An approval is a RemediationApproval object with your Kubernetes user name
// in it. An admission policy checks the name is really yours, and Sophron
// records it in the audit log as kube:<you>.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	authnv1 "k8s.io/api/authentication/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	v1 "github.com/Shiva-2103/sophron/api/v1alpha1"
	"github.com/Shiva-2103/sophron/internal/operator"
)

// version is set at build time.
var version = "dev"

const usage = `Approve Sophron fixes from the terminal.

Usage:
  kubectl sophron fixes   [--all]                 fixes waiting for a decision (--all: recent ones too)
  kubectl sophron approve <id> [--reason TEXT] [--yes]
  kubectl sophron deny    <id> [--reason TEXT] [--yes]
  kubectl sophron policy                          the live RemediationPolicy
  kubectl sophron whoami                          the name your approvals carry
  kubectl sophron version

Flags for every command:
  -n, --namespace   where Sophron runs (default sophron)
  --context         kubeconfig context
  --kubeconfig      kubeconfig file
`

type client struct {
	dyn  dynamic.Interface
	kube kubernetes.Interface
	ns   string
	out  io.Writer
	in   io.Reader
	wait time.Duration
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer, in io.Reader) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(out, usage)
		return nil
	}
	cmd, rest := args[0], args[1:]
	if cmd == "version" {
		fmt.Fprintln(out, "kubectl-sophron", version)
		return nil
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	ns := fs.String("namespace", "sophron", "")
	fs.StringVar(ns, "n", "sophron", "")
	kctx := fs.String("context", "", "")
	kcfg := fs.String("kubeconfig", "", "")
	reason := fs.String("reason", "", "")
	yes := fs.Bool("yes", false, "")
	all := fs.Bool("all", false, "")
	wait := fs.Duration("timeout", 60*time.Second, "")
	// Let flags come after the fix number: approve 7 --reason x.
	var pos []string
	for len(rest) > 0 {
		if err := fs.Parse(rest); err != nil {
			return fmt.Errorf("%w\n\n%s", err, usage)
		}
		rest = fs.Args()
		if len(rest) > 0 {
			pos, rest = append(pos, rest[0]), rest[1:]
		}
	}

	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	if *kcfg != "" {
		rules.ExplicitPath = *kcfg
	}
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, &clientcmd.ConfigOverrides{CurrentContext: *kctx}).ClientConfig()
	if err != nil {
		return fmt.Errorf("kubeconfig: %w", err)
	}
	cfg.UserAgent = "kubectl-sophron/" + version
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return err
	}
	kube, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return err
	}
	c := &client{dyn: dyn, kube: kube, ns: *ns, out: out, in: in, wait: *wait}
	ctx := context.Background()

	switch cmd {
	case "fixes", "list", "ls":
		return c.fixes(ctx, *all)
	case "approve", "deny":
		if len(pos) != 1 {
			return fmt.Errorf("say which fix: kubectl sophron %s <id>", cmd)
		}
		return c.decide(ctx, cmd, pos[0], *reason, *yes)
	case "policy":
		return c.policy(ctx)
	case "whoami":
		who, err := c.whoami(ctx)
		if err == nil {
			fmt.Fprintln(out, who)
		}
		return err
	}
	return fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
}

func (c *client) whoami(ctx context.Context) (string, error) {
	r, err := c.kube.AuthenticationV1().SelfSubjectReviews().Create(ctx, &authnv1.SelfSubjectReview{}, metav1.CreateOptions{})
	if err != nil {
		return "", fmt.Errorf("ask the API server who you are: %w", err)
	}
	if r.Status.UserInfo.Username == "" {
		return "", errors.New("the API server did not say who you are")
	}
	return r.Status.UserInfo.Username, nil
}

func (c *client) remediations(ctx context.Context) ([]v1.Remediation, error) {
	list, err := c.dyn.Resource(operator.RemediationGVR).Namespace(c.ns).List(ctx, metav1.ListOptions{})
	if apierrors.IsNotFound(err) {
		return nil, errors.New("no Remediation resource: is Sophron 0.2 or newer installed, with its CRDs?")
	}
	if err != nil {
		return nil, err
	}
	out := make([]v1.Remediation, 0, len(list.Items))
	for i := range list.Items {
		var r v1.Remediation
		if runtime.DefaultUnstructuredConverter.FromUnstructured(list.Items[i].Object, &r) == nil {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b v1.Remediation) int { return int(b.Spec.ID - a.Spec.ID) })
	return out, nil
}

func (c *client) fixes(ctx context.Context, all bool) error {
	list, err := c.remediations(ctx)
	if err != nil {
		return err
	}
	return printFixes(c.out, list, all, time.Now())
}

func printFixes(out io.Writer, list []v1.Remediation, all bool, now time.Time) error {
	tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSTATUS\tCHANGE\tWORKLOAD\tDECIDED BY\tAGE")
	shown := 0
	for _, r := range list {
		if !all && r.Status.Phase != "pending" {
			continue
		}
		if all && shown >= 20 {
			break
		}
		change := r.Spec.Action.Summary
		if change == "" {
			change = r.Spec.Action.Kind + " " + r.Spec.Action.Value
		}
		age := ""
		if r.Status.RequestedAt != nil {
			age = short(now.Sub(r.Status.RequestedAt.Time))
		}
		by := r.Status.DecidedBy
		if by == "" {
			by = "-"
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s/%s\t%s\t%s\n", r.Spec.ID, r.Status.Phase, change, r.Spec.Action.Namespace, r.Spec.Action.WorkloadName, by, age)
		shown++
	}
	if shown == 0 {
		if err := tw.Flush(); err != nil {
			return err
		}
		if all {
			fmt.Fprintln(out, "No fixes yet.")
		} else {
			fmt.Fprintln(out, "Nothing is waiting for a decision. (--all shows recent fixes)")
		}
		return nil
	}
	return tw.Flush()
}

func short(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

func (c *client) decide(ctx context.Context, decision, arg, reason string, yes bool) error {
	id, err := operator.IDFromName(arg)
	if err != nil {
		return err
	}
	u, err := c.dyn.Resource(operator.RemediationGVR).Namespace(c.ns).Get(ctx, operator.Name(id), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return fmt.Errorf("no fix #%d in namespace %s (kubectl sophron fixes --all)", id, c.ns)
	}
	if err != nil {
		return err
	}
	var r v1.Remediation
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &r); err != nil {
		return err
	}
	if r.Status.Phase != "pending" {
		return fmt.Errorf("fix #%d is %s, not waiting for a decision", id, r.Status.Phase)
	}
	who, err := c.whoami(ctx)
	if err != nil {
		return err
	}
	verb := strings.ToUpper(decision[:1]) + decision[1:]
	fmt.Fprintf(c.out, "%s fix #%d as %s:\n  %s\n  on %s/%s, because: %s\n", verb, id, who, r.Spec.Action.Summary, r.Spec.Action.Namespace, r.Spec.Action.WorkloadName, r.Spec.Finding.Title)
	if !yes {
		fmt.Fprint(c.out, "Continue? [y/N] ")
		var ans string
		_, _ = fmt.Fscanln(c.in, &ans)
		if a := strings.ToLower(strings.TrimSpace(ans)); a != "y" && a != "yes" {
			return errors.New("cancelled")
		}
	}
	a := v1.RemediationApproval{
		TypeMeta:   metav1.TypeMeta{APIVersion: v1.APIVersion, Kind: v1.ApprovalKind},
		ObjectMeta: metav1.ObjectMeta{GenerateName: fmt.Sprintf("fix-%d-%s-", id, decision), Namespace: c.ns},
		Spec:       v1.RemediationApprovalSpec{Remediation: operator.Name(id), Decision: decision, Approver: who, Reason: reason},
	}
	m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&a)
	if err != nil {
		return err
	}
	created, err := c.dyn.Resource(operator.ApprovalGVR).Namespace(c.ns).Create(ctx, &unstructured.Unstructured{Object: m}, metav1.CreateOptions{FieldManager: "kubectl-sophron"})
	if apierrors.IsForbidden(err) {
		return fmt.Errorf("not allowed: %w\n(ask for the sophron-approver role)", err)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(c.out, "Sent %s; waiting for Sophron…\n", created.GetName())
	deadline := time.Now().Add(c.wait)
	for time.Now().Before(deadline) {
		got, err := c.dyn.Resource(operator.ApprovalGVR).Namespace(c.ns).Get(ctx, created.GetName(), metav1.GetOptions{})
		if err == nil {
			phase, _, _ := unstructured.NestedString(got.Object, "status", "phase")
			msg, _, _ := unstructured.NestedString(got.Object, "status", "message")
			switch phase {
			case v1.ApprovalPhaseDone:
				fmt.Fprintln(c.out, "✓", msg)
				return nil
			case v1.ApprovalPhaseRefused:
				return fmt.Errorf("refused: %s", msg)
			}
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("no answer from Sophron after %s; check kubectl -n %s get remediationapproval %s", c.wait, c.ns, created.GetName())
}

func (c *client) policy(ctx context.Context) error {
	u, err := c.dyn.Resource(operator.PolicyGVR).Get(ctx, v1.PolicyName, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		fmt.Fprintln(c.out, "No RemediationPolicy named default: Sophron uses the policy from its Helm values.")
		return nil
	}
	if err != nil {
		return err
	}
	var p v1.RemediationPolicy
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, &p); err != nil {
		return err
	}
	fmt.Fprintln(c.out, operator.Describe(operator.PolicyFromSpec(p.Spec)))
	state := "in use"
	if !p.Status.Active {
		state = "NOT in use"
	}
	if p.Status.Message != "" && p.Status.Message != "in use" {
		state += ": " + p.Status.Message
	}
	fmt.Fprintln(c.out, "Status:", state)
	return nil
}
