#!/usr/bin/env node

const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

const baseURL = process.env.JARVIS_DEMO_URL || "http://127.0.0.1:3000";
const token = process.env.JARVIS_DEMO_TOKEN;
const outputDirectory = path.resolve(process.env.JARVIS_DEMO_OUTPUT || "artifacts/demo");
const rawDirectory = path.join(outputDirectory, "raw");

if (!token) {
	console.error("JARVIS_DEMO_TOKEN is required");
	process.exit(2);
}

fs.mkdirSync(rawDirectory, { recursive: true });

const pause = (milliseconds) => new Promise((resolve) => setTimeout(resolve, milliseconds));

async function chapter(page, title, detail, milliseconds = 2200) {
	await page.evaluate(({ title, detail }) => {
		document.getElementById("jarvis-demo-chapter")?.remove();
		const element = document.createElement("div");
		element.id = "jarvis-demo-chapter";
		element.innerHTML = `<strong>${title}</strong><span>${detail}</span>`;
		element.style.cssText = [
			"position:fixed", "left:50%", "bottom:34px", "transform:translateX(-50%)",
			"z-index:2147483647", "display:flex", "align-items:center", "gap:14px",
			"max-width:900px", "padding:12px 18px", "border-radius:10px",
			"background:rgba(7,18,34,.94)", "color:white", "box-shadow:0 12px 36px rgba(0,0,0,.3)",
			"font-family:ui-sans-serif,system-ui,sans-serif", "pointer-events:none"
		].join(";");
		element.querySelector("strong").style.cssText = "font-size:14px;white-space:nowrap";
		element.querySelector("span").style.cssText = "font-size:11px;color:#cbd5e1;line-height:1.4";
		document.body.appendChild(element);
	}, { title, detail });
	await pause(milliseconds);
	await page.evaluate(() => document.getElementById("jarvis-demo-chapter")?.remove());
}

async function visit(page, route, title, detail, options = {}) {
	await page.goto(`${baseURL}${route}`, { waitUntil: "networkidle" });
	await pause(700);
	await chapter(page, title, detail, options.chapterTime || 2400);
	if (options.scroll) {
		await page.evaluate(() => window.scrollTo({ top: Math.min(document.body.scrollHeight, 850), behavior: "smooth" }));
		await pause(options.scrollTime || 3200);
	}
	await pause(options.hold || 2400);
}

(async () => {
	const browser = await chromium.launch({ headless: true });
	const context = await browser.newContext({
		viewport: { width: 1440, height: 900 },
		colorScheme: "light",
		recordVideo: { dir: rawDirectory, size: { width: 1280, height: 720 } },
	});
	const page = await context.newPage();
	const video = page.video();

	await page.goto(`${baseURL}/login`, { waitUntil: "networkidle" });
	await pause(1800);
	await page.getByLabel("Personal access token").pressSequentially(token, { delay: 160 });
	await pause(700);
	await page.getByRole("button", { name: "Sign in" }).click();
	await page.waitForURL("**/dashboard", { timeout: 15000 });
	await page.waitForLoadState("networkidle");
	await pause(1300);
	const skipTour = page.getByRole("button", { name: "Skip tour" });
	if (await skipTour.isVisible().catch(() => false)) {
		await skipTour.click();
		await pause(900);
	}
	await chapter(page, "JARVIS Mission Control", "One secure control plane for autonomous agents, authority, risk, and durable execution.", 3200);
	await page.screenshot({ path: path.join(outputDirectory, "jarvis-demo-poster.png"), fullPage: false });

	await visit(page, "/agents", "Agent Fleet", "Inspect identity, owner, model, authority, trust, cost, mission, and current work.", { hold: 2600 });
	await visit(page, "/devices", "Computer Agents", "Provision a small Jenkins-style worker with an outbound signed HTTPS connection.", { scroll: true, scrollTime: 4200, hold: 1600 });
	await visit(page, "/authority", "Authority Explorer", "See the effective permissions an agent can exercise and where each grant came from.", { hold: 2800 });
	await visit(page, "/approvals", "Human Approval Center", "High-impact actions expose risk, blast radius, evidence, reversibility, and exact approval scope.", { hold: 2800 });
	await visit(page, "/security", "Security Command Center", "Detect anomalies, prompt injection, blocked actions, compromised identities, and suspicious domains.", { scroll: true, scrollTime: 2700, hold: 1500 });
	await visit(page, "/replay", "Black Box Replay", "Reconstruct context, plans, tool calls, policies, evidence, approvals, and counterfactual outcomes.", { hold: 3000 });
	await visit(page, "/audit", "Immutable Audit Receipts", "Every action links identity, delegated authority, policy evaluation, risk, and cryptographic receipt history.", { hold: 3000 });
	await visit(page, "/settings/vault", "Credential Vault", "Provider secrets stay in the central control plane and are never delivered to computer agents.", { hold: 2800 });

	await chapter(page, "Reason freely. Act only with authority.", "JARVIS makes autonomous work durable, observable, governable, and immediately controllable.", 4500);
	await page.close();
	await context.close();
	await browser.close();

	const recordedPath = await video.path();
	const finalPath = path.join(outputDirectory, "jarvis-demo.webm");
	fs.copyFileSync(recordedPath, finalPath);
	console.log(finalPath);
})().catch((error) => {
	console.error(error);
	process.exit(1);
});
