# Sophron launch film

---

## ***Overview***

A 12-second launch film, 1920×1080, 30 fps. One incident card travels through every scene.

| File | What |
|---|---|
| `sophron-launch.mp4` | Silent version (X / LinkedIn autoplay muted) |
| `sophron-launch-sound.mp4` | Same film with synthesised pad and effects |
| `film.html` | The film: one `render(t)` draws any frame. Open `film.html?t=6.5` |
| `render.py` | Renders each scene to `scenes/<name>.mp4`, then joins them |
| `sound.py` | Synthesises the sound (numpy/scipy, no samples), normalises and muxes |
| `stills.py` | Draws single frames for checking: `python3 stills.py 3.3 6.5` |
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

## ***Change a scene***

```bash
npm install                     # only if you want to refresh fonts/ from @fontsource
python3 stills.py 6.5           # look at a frame
python3 render.py approve       # re-render one scene, then join again
python3 sound.py                # rebuild the sound and the sound version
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
