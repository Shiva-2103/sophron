# Sophron website

The landing page: one static page, no build step, nothing loaded from other sites (fonts are bundled).

| File | What it is |
|---|---|
| `index.html` | Hero with the dashboard card, platforms, three points, the "how it works" recording, FAQ, closing card, footer |
| `styles.css` | Colours, type (Plus Jakarta Sans and Inter), glass panels, buttons, the grainy glow |
| `sections.css` | Each section's layout, and the tablet and phone layouts |
| `main.js` | Copy buttons, the card's 3D tilt on scroll, the looping recording |
| `fonts/` | Plus Jakarta Sans, Inter, JetBrains Mono (SIL Open Font License) |
| `assets/` | Logo and icons |
| `_headers`, `vercel.json` | Security headers for Cloudflare Pages / Netlify and for Vercel |

Preview: `npx serve site` and open http://localhost:3000.

## Deploy on Cloudflare Pages

1. Cloudflare dashboard → Workers & Pages → Create → Pages → Connect to Git → this repository.
2. Framework preset: **None**. Build command: *(empty)*. Build output directory: **`site`**.
3. Deploy. Every push to `main` that changes `site/` redeploys.

After a release, update the version in the install command (`--version`) in `index.html`.
