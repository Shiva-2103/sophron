package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v1 "github.com/Shiva-2103/sophron/api/v1alpha1"
)

func TestPrintFixes(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *metav1.Time { m := metav1.NewTime(now.Add(-d)); return &m }
	list := []v1.Remediation{
		{Spec: v1.RemediationSpec{ID: 8, Action: v1.Action{Namespace: "llm", WorkloadName: "llm-server", Summary: "Raise the memory limit to 1280Mi"}},
			Status: v1.RemediationStatus{Phase: "pending", RequestedAt: at(3 * time.Minute)}},
		{Spec: v1.RemediationSpec{ID: 7, Action: v1.Action{Namespace: "llm", WorkloadName: "llm-server", Summary: "Raise the memory limit to 768Mi"}},
			Status: v1.RemediationStatus{Phase: "applied", DecidedBy: "slack:shiva", RequestedAt: at(2 * time.Hour)}},
	}
	var b bytes.Buffer
	_ = printFixes(&b, list, false, now)
	if s := b.String(); !strings.Contains(s, "8  ") || strings.Contains(s, "768Mi") || !strings.Contains(s, "3m") {
		t.Errorf("pending only:\n%s", s)
	}
	b.Reset()
	_ = printFixes(&b, list, true, now)
	if s := b.String(); !strings.Contains(s, "slack:shiva") || !strings.Contains(s, "2h") {
		t.Errorf("all:\n%s", s)
	}
	b.Reset()
	_ = printFixes(&b, list[1:], false, now)
	if !strings.Contains(b.String(), "Nothing is waiting") {
		t.Error(b.String())
	}
}

func TestHelpAndVersionNeedNoCluster(t *testing.T) {
	var b bytes.Buffer
	if err := run(nil, &b, nil); err != nil || !strings.Contains(b.String(), "kubectl sophron approve") {
		t.Errorf("help: %v %s", err, b.String())
	}
	b.Reset()
	if err := run([]string{"version"}, &b, nil); err != nil || !strings.HasPrefix(b.String(), "kubectl-sophron") {
		t.Errorf("version: %v %s", err, b.String())
	}
}
