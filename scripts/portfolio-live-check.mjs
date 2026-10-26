import { readFile, writeFile, mkdir } from 'node:fs/promises';
import { chromium } from '../web/node_modules/playwright/index.mjs';

// Authenticated read-only local acceptance. No model/refresh/trading/publication buttons.
const output = process.env.RORI_PORTFOLIO_REPORT_DIR ?? 'artifacts/project-completion-20261021';
await mkdir(output, { recursive: true });
const token = process.env.RORI_TEST_TOKEN ?? (await readFile('.env', 'utf8')).split('\n').find(line => line.startsWith('JARVIS_API_TOKEN='))?.slice('JARVIS_API_TOKEN='.length).trim().replace(/^['"]|['"]$/g, '');
if (!token) throw Error('Configure the local test identity; never print its token.');
const applications = [
  { name: 'Rori', port: 3000, login: '/api/auth/login', path: '/dashboard', ready: '[data-testid="usage-widget-content"]' },
  { name: 'World Future Radar', port: 3100, login: '/api/auth/login', path: '/radar', ready: 'article' },
  { name: 'Fly-Brain NeuroAI', port: 3200, login: '/login', form: true, path: '/', ready: '#workspace-status' },
  { name: 'Telegram Inbox', port: 3300, login: '/login', form: true, path: '/', ready: '#identity' },
  { name: 'Investment Idea Lab', port: 3400, login: '/api/login', path: '/', ready: 'main h1' },
  { name: 'IncomeManager', port: 3500, login: '/api/login', path: '/', ready: 'main h1' },
  { name: 'Citizen Scientist Lab', port: 3600, login: '/api/login', path: '/', ready: '#main-content h1' },
  { name: 'Mobile App Studio', port: 3700, login: '/api/login', path: '/', ready: 'main h1' },
];
const browser = await chromium.launch({ headless: true });
const results = [];
try {
  for (const app of applications) {
    const origin = `http://127.0.0.1:${app.port}`;
    const context = await browser.newContext({ viewport: { width: 1440, height: 1000 } });
    const result = { name: app.name, url: origin + app.path, status: 'failed', page_errors: [], failed_requests: [] };
    try {
      await context.addInitScript(() => { localStorage.setItem('jarvis:onboarding:v1', 'complete'); localStorage.setItem('science-onboarding-v1', 'seen'); });
      const auth = await context.request.post(origin + app.login, { headers: { Origin: origin }, ...(app.form ? { form: { token } } : { data: { token } }), maxRedirects: 0 });
      result.login_status = auth.status();
      if (![200, 303].includes(auth.status())) throw Error(`Authentication failed (${auth.status()})`);
      const page = await context.newPage();
      page.on('pageerror', error => result.page_errors.push(error.message));
      page.on('response', response => { if (response.status() >= 500 && response.url().startsWith(origin)) result.failed_requests.push({ path: new URL(response.url()).pathname, status: response.status() }); });
      const response = await page.goto(origin + app.path, { waitUntil: 'domcontentloaded', timeout: 60_000 });
      if (response?.status() !== 200 || new URL(page.url()).pathname === '/login') throw Error('Authenticated page unavailable.');
      await page.locator(app.ready).first().waitFor({ timeout: 45_000 });
      result.heading = await page.locator('main h1, h1').first().innerText();
      if (/unavailable|sign in/i.test(result.heading)) throw Error('Backend data unavailable in rendered page.');
      if (app.name === 'Fly-Brain NeuroAI') {
        await page.waitForFunction(() => !/loading/i.test(document.querySelector('#workspace-status')?.textContent ?? 'loading'), undefined, { timeout: 20_000 });
        result.workspace_status = await page.locator('#workspace-status').innerText();
        if (/unavailable|failed|error/i.test(result.workspace_status)) throw Error('Private project workspace did not load.');
      }
      if (app.name === 'World Future Radar') {
        result.cards = await page.locator('article').count();
        result.reference_controls = await page.getByRole('button', { name: /sources|references|evidence|important/i }).count();
        await page.screenshot({ path: `${output}/radar-live.png`, fullPage: true });
      }
      result.desktop_overflow = await page.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1);
      await page.setViewportSize({ width: 390, height: 844 });
      // React Flow/Recharts resize observers settle after the viewport event.
      await page.waitForFunction(() => document.documentElement.scrollWidth <= innerWidth + 1, undefined, { timeout: 5_000 });
      result.mobile_overflow = await page.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1);
      if (result.desktop_overflow || result.mobile_overflow) throw Error('Page overflows the viewport.');
      if (result.page_errors.length || result.failed_requests.length) throw Error('Runtime or server errors during read-only acceptance.');
      result.status = 'passed';
    } catch (error) { result.error = error.message; }
    finally { await context.close(); }
    results.push(result); console.log(`${app.name}: ${result.status}${result.error ? ` — ${result.error}` : ''}`);
    await writeFile(`${output}/live-applications.json`, JSON.stringify({ checked_at: new Date().toISOString(), scope: 'Authenticated local read-only pages, not provider execution or production certification.', applications: results }, null, 2));
  }
} finally { await browser.close(); }
if (results.some(result => result.status !== 'passed')) process.exitCode = 1;
