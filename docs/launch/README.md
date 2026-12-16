# Sophron films

---

## ***Overview***

Two films, 1920×1080, 30 fps, built from HTML (no screenshots) with synthesised sound.

| Film | Length | Silent | With sound | Source |
|---|---|---|---|---|
| Launch (hook → problem → fix → end card) | 12.0 s | `sophron-launch.mp4` | `sophron-launch-sound.mp4` | `film.html`, `sound.py` |
| Product (problem → promise → dashboard → Slack → approvals → receipt → install) | 25.5 s | `sophron-product.mp4` | `sophron-product-sound.mp4` | `product.html`, `sound_product.py` |

| File | What |
|---|---|
| `film.html`, `product.html` | The films: one `render(t)` draws any frame. Open `product.html?t=9.5` |
| `render.py` | Renders each scene to `scenes/<film>/<name>.mp4`, then joins them (`--film product`) |
| `sound.py`, `sound_product.py`, `synth.py` | Pad and effects (numpy/scipy, no samples), loudnorm −16 LUFS, mux |
| `stills.py` | Draws single frames for checking: `python3 stills.py --film product 9.5` |
| `fonts/` | Plus Jakarta Sans, Inter, JetBrains Mono from `@fontsource` (`package.json`) |

> **One message:** Sophron tells you what broke and what it costs, and fixes it only when you say yes.

---

## ***Scenes***

| Time | Beat | On screen | Source |
|---|---|---|---|
| 0–2 s | Hook | *Why did the model pod restart again?* (typed) | — |
| 2–4 s | Problem | `llm-server` OOMKilled, limit `512Mi`, "It's down. And still billed." | `chaos.sh oom` |
| 4–5.4 s | Diagnosis | "Caught in 45 s", "Needs ~900 MiB. The limit is 512Mi." | `make rules-check`, Phase 3 lab results |
| 5.4–7.6 s | Approve | Slack message and dashboard approvals, `512Mi → 768Mi`, approved by `slack:shiva` | The detector's fix; the audit actor format |
| 7.6–9 s | Receipt | Fixed · verified, `768Mi ✓`, "$0.33 per 1M tokens · serving again" | Phase 4 cost check under load |
| 9–12 s | End card | Logo, *Every problem has a price. Every fix has a receipt.*, repo URL | — |

---

## ***Product film scenes***

| Time | Beat | On screen | Source |
|---|---|---|---|
| 0–4.8 s | Problem | *Running LLMs on Kubernetes?* · OOMKilled 2 restarts in 15 min · 80% idle · $?? per 1M tokens | Lab Slack alert; Phase 4 cost check |
| 4.8–7.6 s | Promise | Logo, *Prudent operations for self-hosted LLMs on Kubernetes*, tagline | README |
| 7.6–11.6 s | Dashboard | Overview: $243/month ($0.33/h × 730), $0.97 per 1M tokens, 0 of 1 serving, 80% idle; zoom to *Needs you* | Phase 4 lab numbers |
| 11.6–14.8 s | Diagnose | Slack alert: 512Mi limit, peak 498 MiB, 2 restarts; 6 detectors with lab catch times | `docs/assets/slack.png`, Phase 3 results |
| 14.8–18.4 s | Approve | Slack, dashboard and `kubectl sophron fixes`; one press, all three agree | Phase 6b |
| 18.4–21.0 s | Receipt | Resolved, 512Mi → 768Mi, 1 of 1 Ready, open for 6m 30s; hash-chained audit log | Lab Slack alert, audit actions |
| 21.0–22.8 s | Install | `helm install sophron oci://ghcr.io/shiva-2103/charts/sophron` | README |
| 22.8–25.5 s | End | Logo, tagline, repo, Apache-2.0 | — |

**Product voice-over (~55 words):**

| Beat | Line |
|---|---|
| Problem | Running LLMs on Kubernetes? Pods crash, nodes sit idle, and nobody knows what a token costs. |
| Promise | Meet Sophron. |
| Dashboard | See what every model costs, down to the token. |
| Diagnose | When something breaks, it tells you why. |
| Approve | Approve in Slack, the dashboard, or kubectl. |
| Receipt | Fixed, verified, on the record. |
| Install / End | One helm install. Sophron. Open source. |

---

## ***Change a scene***

```bash
npm install                     # only if you want to refresh fonts/ from @fontsource
python3 stills.py 6.5           # look at a frame
python3 render.py approve       # re-render one scene, then join again
python3 sound.py                # rebuild the sound and the sound version
python3 render.py --film product dashboard && python3 sound_product.py   # product film
```

> Scene times live in `SCENES` in `film.html`; effect times in `sound.py`. Change them together.

---

## ***Voice-over (optional, ~12 s)***

| Beat | Line |
|---|---|
| Hook | Model pod restarting again? |
| Problem | It's down, and still billed. |
| Diagnosis | Sophron found why in forty-five seconds. |
| Approve | Approve the fix in Slack or the dashboard. |
| End | Fixed, with a receipt. Sophron. |

---

> **Issues Faced & Resolutions**
> | Issue | Resolution |
> |---|---|
> | Typing ticks peaked over −1.5 dBTP after AAC encoding | Softer attack, narrower band, every tick at the same peak; limiter after `loudnorm` |
> | Dashboard row wrapped into its status pill | Shorter row text: `llm-server → 768Mi` |
{.is-danger}

> **Useful Links**
> - [Phase 3 lab results](../learning/03-phase-3-rules-engine.md)
> - [Phase 4 cost numbers](../learning/04-phase-4-cost-engine.md)
{.is-info}

-----
