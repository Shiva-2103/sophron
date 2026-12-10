// End-to-end check of the dashboard against the demo server (go run ./hack/demo).
// Signs in, opens every page at desktop and phone width, approves the waiting
// fix, and fails on any page error, console error, failed request, sideways
// scroll or "Can't reach the Sophron API" card.
//
//   BASE=http://localhost:8090 node test.mjs      (screenshots go to ./shots)
import { chromium } from "playwright";
import { mkdirSync } from "node:fs";

const BASE = process.env.BASE || "http://localhost:8090";
const PAGES = ["overview", "models", "models/llm/llm-server", "problems", "approvals", "cost", "activity", "setup"];
mkdirSync("shots", { recursive: true });

const problems = [];
const fail = (msg) => { problems.push(msg); console.log("FAIL", msg); };
const ok = (msg) => console.log("ok  ", msg);

const browser = await chromium.launch();
try {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const page = await ctx.newPage();
  page.on("pageerror", (e) => fail(`page error: ${e.message}`));
  page.on("console", (m) => {
    // A wrong password answers 401 on purpose; the browser logs it.
    if (m.type() === "error" && !/status of 401/.test(m.text())) fail(`console error: ${m.text()}`);
  });
  page.on("requestfailed", (r) => fail(`request failed: ${r.url()} ${r.failure()?.errorText}`));
  page.on("response", (r) => { if (r.status() >= 500) fail(`${r.status()} from ${r.url()}`); });

  // Sign in: a wrong password first, then the right one.
  await page.goto(BASE + "/#/overview");
  await page.waitForSelector("#loginform");
  await page.fill("#pw", "wrong-password");
  await page.click("#signin");
  await page.waitForFunction(() => document.getElementById("err").textContent.length > 0);
  ok("wrong password is refused");
  await page.fill("#pw", "demo-password-1");
  await page.click("#signin");
  await page.waitForSelector(".rail");
  ok("signed in");

  const check = async (name, width) => {
    await page.waitForFunction(() => !document.querySelector("#content .boot"), null, { timeout: 15000 });
    await page.waitForTimeout(300);
    const text = await page.textContent("#content");
    if (/Can't reach the Sophron API/.test(text)) fail(`${name} @${width}: API error card`);
    const sw = await page.evaluate(() => document.documentElement.scrollWidth);
    if (sw > width + 1) fail(`${name} @${width}: page is ${sw}px wide (scrolls sideways)`);
    await page.screenshot({ path: `shots/${width}-${name.replace(/\//g, "_")}.png`, fullPage: true });
  };

  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: width > 500 ? 900 : 844 });
    for (const p of PAGES) {
      await page.goto(`${BASE}/#/${p}`);
      await check(p, width);
      ok(`${p} @${width}`);
    }
  }
  await page.setViewportSize({ width: 1440, height: 900 });

  // Overview content.
  await page.goto(BASE + "/#/overview");
  await check("overview-again", 1440);
  if ((await page.locator(".kpis .kpi").count()) !== 4) fail("overview should show 4 numbers");
  if (!/fix/.test(await page.textContent("#lede"))) fail("the greeting line should mention the waiting fix");
  for (const tab of ["tokens", "cpm", "spend"]) {
    await page.click(`[data-tab="ochart:${tab}"]`);
    await page.waitForSelector(`[data-tab="ochart:${tab}"].on`);
  }
  ok("chart tabs switch");
  for (const r of ["7d", "1h", "24h"]) {
    await page.click(`[data-range="${r}"]`);
    await page.waitForSelector(`[data-range="${r}"].on`);
    await check(`overview-${r}`, 1440);
  }
  ok("time ranges switch");

  // Hover card on the chart.
  const hit = page.locator("[data-chart]").first();
  const box = await hit.boundingBox();
  await page.mouse.move(box.x + box.width * 0.5, box.y + box.height * 0.5);
  if (!(await page.locator(".ctip").first().isVisible())) fail("chart hover card should show");
  else ok("chart hover card shows");

  // Approve the waiting fix from Needs you: two clicks.
  const approve = page.locator('[data-decide$=":approve"]').first();
  if (!(await approve.count())) fail("no fix to approve on the overview");
  else {
    await page.fill(".need .reason", "checked by the UI test");
    await approve.click();
    await page.waitForFunction(() => /Click again/.test(document.querySelector('[data-decide$=":approve"]').textContent));
    await page.locator('[data-decide$=":approve"]').first().click();
    await page.waitForSelector(".toast");
    const t = await page.textContent(".toast");
    if (!/applied/.test(t)) fail(`approve toast: ${t}`);
    await page.waitForFunction(() => !document.querySelector('a.nav[href="#/approvals"] .badge'), null, { timeout: 15000 });
    ok("fix approved, badge gone");
    await page.goto(BASE + "/#/activity");
    await check("activity-after", 1440);
    if (!/checked by the UI test/.test(await page.textContent("#content"))) fail("the reason should be in the audit log");
    else ok("reason is in the audit log");
  }

  // Sign out.
  await page.click("#logout");
  await page.waitForSelector("#loginform");
  ok("signed out");
  const me = await page.evaluate(async () => (await fetch("/api/v1/me")).json());
  if (me.loggedIn) fail("still signed in after sign-out");

  // Without the X-Sophron header a POST is refused (CSRF guard).
  const csrf = await page.evaluate(async () => (await fetch("/api/v1/fixes/1/approve", { method: "POST" })).status);
  if (csrf !== 403 && csrf !== 401) fail(`POST without X-Sophron returned ${csrf}`);
  else ok("cross-site style POST refused");
} finally {
  await browser.close();
}

if (problems.length) {
  console.log(`\n${problems.length} problem(s)`);
  process.exit(1);
}
console.log("\nall dashboard checks passed");
