# Phase 6b: real-time test

---

## ***Overview***

One real incident loop, end to end, on a **non-kind cluster** installed from the **published chart**. Run it **twice**: once by us, once following only the README.

| | |
|---|---|
| Cluster | Any small cluster you own (k3s on one EC2, EKS, AKS, GKE). Not kind. |
| Chart | `oci://ghcr.io/shiva-2103/charts/sophron`, the version being released |
| Values | [`lab/helm/values-realtime.yaml`](../lab/helm/values-realtime.yaml) |
| Model | the lab llama.cpp model (`lab/llm`), namespace `llm`, deployment `llm-server`, container `llama-server` |
| Watcher | [`lab/scripts/realtime.sh`](../lab/scripts/realtime.sh): timestamps every change to `.lab/realtime-<time>.log` |
| Slack | a test channel, two people: one in `slack.approvers`, one not |

> Secrets (Slack webhook, `xapp-` token, passwords) go only through hidden prompts into Kubernetes Secrets. Never in chat, Git, shell history or logs.

---

## ***Who does what***

| Part | Owner |
|---|---|
| Code, chart, CRDs, plugin, CI, this runbook, the watcher script | Claude (done in the Phase 6b PR) |
| Merge PRs, tag the release | You |
| Cluster, Prometheus, model, Slack app and channel, the two Slack users | You |
| Run the 15 steps, fill the **Measured** column | You (Claude reads the log and writes the report) |

---

## ***Setup***

```bash
# 0. Prometheus + the lab model (from the repo root; same as make lab-up, without kind)
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm upgrade --install monitoring prometheus-community/kube-prometheus-stack \
  -n monitoring --create-namespace -f lab/monitoring/values.yaml --wait --timeout 10m
kubectl apply -f lab/llm/model-server.yaml && kubectl -n llm rollout status deploy/llm-server --timeout=15m

# 1. CRDs, then Sophron from the published chart
V=0.2.0
helm pull oci://ghcr.io/shiva-2103/charts/sophron --version $V --untar
kubectl apply --server-side -f sophron/crds/
kubectl create ns sophron
read -rsp "Slack webhook URL: " HOOK; echo
read -rsp "Slack app token xapp-: " APPTOKEN; echo
kubectl -n sophron create secret generic sophron-slack \
  --from-literal=webhook-url="$HOOK" --from-literal=app-token="$APPTOKEN"; unset HOOK APPTOKEN
helm install sophron oci://ghcr.io/shiva-2103/charts/sophron --version $V -n sophron \
  -f lab/helm/values-realtime.yaml --set slack.existingSecret=sophron-slack \
  --set 'slack.approvers={U_APPROVER}' --set "approvals.approverUsers={$(kubectl auth whoami -o jsonpath='{.status.userInfo.username}')}"

# 2. Plugin (from the release page) and the watcher, in a second terminal
kubectl sophron whoami
lab/scripts/realtime.sh
```

> `kubectl sophron whoami` must print the same name you passed to `approverUsers`. On EKS it is often `arn:aws:sts::…:assumed-role/…`; pass that exact string.

---

## ***The 15 steps***

| # | Do | Expect | Pass | Measured |
|---|---|---|---|---|
| 1 | Baseline: Setup page, `kubectl get rpol default`, `kubectl sophron fixes` | Setup all green incl. **Operator**, **RemediationPolicy**, **kubectl approvals**; no findings | all ok | |
| 2 | `lab/scripts/chaos.sh oom` | Model pod OOMKilled | | time T0 = |
| 3 | Wait | Finding *OOM*, fix `set-memory-limit 768Mi` pending; Slack card with buttons | detect < 3 min, Slack < 30 s after | |
| 4 | Press **Approve** as the Slack user **not** in approvers | Refused in Slack; fix still pending; audit has nothing applied | always | |
| 5 | Press **Approve** as the approver | Limit becomes 768Mi; audit `slack:<id>` | apply < 10 s | |
| 6 | `chaos.sh oom` again; while the fix waits: `kubectl -n sophron rollout restart deploy/sophron` | Same fix still pending after the restart (`kubectl get rem`) | always | |
| 7 | `kubectl sophron approve <id> --reason "rt step 7"` | Applied; audit `kube:<you>`; `rapp` status Done | apply < 10 s | |
| 8 | `chaos.sh oom` again; approve in the **dashboard** | Applied; audit `admin` | apply < 10 s | |
| 9 | Wait ~5 min | Each fix verified (or superseded); receipt on the History page | verify < 5 min | |
| 10 | `chaos.sh queue` | Finding *queue*; **no** scale-up applied from dashboard, Slack or kubectl (policy `scale-up: never`) | always | |
| 11 | `chaos.sh rollout` | Finding *rollout stuck*; fix `rollout-undo`; approve; rollout back | detect < 3 min | |
| 12 | `chaos.sh oom`; while pending: `kubectl -n llm set resources deploy/llm-server -c llama-server --limits=memory=1Gi`; then approve | Refused: *changed by hand since this fix was proposed*; fix **obsolete**; your 1Gi stays | always | |
| 13 | `kubectl patch rpol default --type merge -p '{"spec":{"approvalTTL":"5m"}}'`; `chaos.sh oom`; wait 6 min | Fix **expired**; audit `policy.changed` then `fix.expired`; Setup shows TTL 5m | expiry 5–6 min | |
| 14 | Audit page | Chain shows `slack:`, `kube:`, `admin`, `policy.changed`, `fix.drifted`, `fix.expired`; nothing missing | always | |
| 15 | `chaos.sh reset`; `kubectl patch rpol default --type merge -p '{"spec":{"approvalTTL":""}}'` | Model healthy; findings resolve | | |

> Note the **model downtime minutes** (pod not Ready) per incident and the **cluster cost** of the run (from the Cost page).

---

## ***Pass targets***

| Target | Goal | Run 1 | Run 2 (README only) |
|---|---|---|---|
| Detect | < 3 min | | |
| Slack alert after finding | < 30 s | | |
| Apply after approve | < 10 s | | |
| Verify | < 5 min | | |
| Wrong approver refused | always | | |
| `never` holds on every path | always | | |
| Pending survives restart | always | | |
| Audit complete | always | | |
| Model downtime | note it | | |
| Run cost | note it | | |

---

> [!] **Issues Faced & Resolutions**
> | Issue | Resolution |
> |---|---|
> | `helm upgrade` does not update CRDs | `kubectl apply --server-side -f sophron/crds/` first |
> | `kubectl sophron approve` refused: *must be your own Kubernetes user name* | the admission policy works; `approverUsers` must match `kubectl sophron whoami` |
> | Setup: *kubectl approvals* not ok | cluster without `ValidatingAdmissionPolicy` (Kubernetes < 1.30): approvals from kubectl are refused on purpose |
{.is-danger}

> **Useful Links**
> - [Architecture §6 Operator](ARCHITECTURE.md)
> - [Learning note: Phase 6b](learning/06-phase-6-operator.md)
> - [Roadmap](ROADMAP.md)
{.is-info}

-----
