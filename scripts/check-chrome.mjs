// Start the preferred local ERP profile, then run make web-test-chrome.
// To check a subset, use make web-test-chrome ERP_CHROME_ROUTES="/erp/catalog /erp/dashboard".
import assert from 'node:assert/strict';
import { globSync, readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const { chromium } = createRequire(resolve(root, '../linear-bits/web/package.json'))(
  '@playwright/test',
);
const redirects = new Map([
  ['/erp/workflow/logic-studio', '/erp/workflow/logic'],
  ['/erp/payroll/loan', '/erp/payroll/loans'],
]);

// The account store returns 404 until a user has saved a value for a preference.
function preferenceReadLimit(path) {
  if (!path.startsWith('/api/extension-storage/')) return 0;
  const key = path.slice('/api/extension-storage/'.length);
  if (/^erp-price-tags\/(?:custom-templates|template-preferences)\.v1$/.test(key)) return 2;
  return Number(
    key === 'erp-prefs/preferences.v1' ||
      key === 'erp-prefs/saved-views.v1' ||
      key === 'erp-dev-tools/bundle.v1' ||
      key === 'erp-docs/bookmarks.v1' ||
      key === 'erp-price-tags/projects.index.v1' ||
      /^erp-knowledge\/bookmarks\.(?:personal|[a-f0-9-]{36})\.(?:default|[a-f0-9-]{36})$/i.test(
        key,
      ) ||
      /^erp-dashboard\/layout\.(?:personal|[a-f0-9-]{36})$/i.test(key) ||
      /^erp-reports\/pivots\.(?:personal|[a-f0-9-]{36})\.(?:default|[a-f0-9-]{36})$/i.test(key),
  );
}

async function routes() {
  const paths = new Set();
  for (const file of globSync('web/modules/*/*/module.ts', { cwd: root }).sort()) {
    const { default: mod } = await import(resolve(root, file));
    const base = '/erp/' + mod.id;
    paths.add(base);
    for (const { href, path } of mod.pages ?? []) {
      if (path && !href && !/[:*]/.test(path)) paths.add(base + '/' + path);
    }
    for (const entity of mod.entities ?? []) paths.add(base + '/' + entity.id);
  }
  assert(paths.size, 'No ERP modules found');
  const selected = process.argv.slice(2);
  for (const path of selected) assert(paths.has(path), 'Unknown static ERP route ' + path);
  return selected.length ? selected : [...paths];
}

function localOrigin(url) {
  const { origin, hostname, protocol } = new URL(url);
  assert(
    ['localhost', '127.0.0.1', '[::1]'].includes(hostname) && /^https?:$/.test(protocol),
    'Chrome checks require a local ERP profile',
  );
  return origin;
}

async function signIn(context) {
  const config = JSON.parse(readFileSync(resolve(root, '.env.local-credentials.json'), 'utf8'));
  const profile = config.profiles[config.preferred_erp_profile];
  const web = localOrigin(profile.web_url);
  const api = localOrigin(profile.api_url);
  const account = profile.accounts[0];
  const password = account.password_file
    ? readFileSync(resolve(root, account.password_file), 'utf8').trim()
    : account.password;
  const response = await context.request.post(api + '/api/auth/login', {
    headers: { Origin: web },
    data: { identifier: account.username, password },
    maxRedirects: 0,
  });
  assert(response.ok(), 'Local ERP sign-in failed with HTTP ' + response.status());
  return web;
}

async function sweep(browser, paths, width, web, storageState) {
  const context = await browser.newContext({
    storageState,
    viewport: { width, height: width < 600 ? 844 : 950 },
    serviceWorkers: 'block',
  });
  try {
    const page = await context.newPage();
    const faults = new Set();
    const pending = new Set();
    let changed = Date.now();
    const preferenceReads = new Map();
    page.on('pageerror', (err) => faults.add('uncaught ' + err.name));
    page.on('console', (message) => {
      if (
        message.type() === 'error' &&
        !/Failed to load resource|net::ERR_ABORTED/.test(message.text())
      ) {
        faults.add(
          message.text().startsWith('WebSocket connection') ? 'WebSocket error' : 'console error',
        );
      }
    });
    page.on('request', (request) => {
      if (
        ['fetch', 'xhr', 'script'].includes(request.resourceType()) &&
        !request.url().includes('events/stream')
      ) {
        pending.add(request);
        changed = Date.now();
      }
    });
    for (const event of ['requestfinished', 'requestfailed']) {
      page.on(event, (request) => {
        if (pending.delete(request)) changed = Date.now();
        if (event === 'requestfailed' && request.failure()?.errorText !== 'net::ERR_ABORTED')
          faults.add('request failed');
      });
    }
    page.on('response', (response) => {
      const request = response.request();
      const path = new URL(response.url()).pathname;
      if (response.status() >= 400) pending.delete(request);
      const limit = request.method() === 'GET' ? preferenceReadLimit(path) : 0;
      if (limit) {
        const count = (preferenceReads.get(path) ?? 0) + 1;
        if (count > limit) faults.add('repeated preference reads');
        preferenceReads.set(path, count);
        if (response.status() === 404) return;
      }
      if (response.status() >= 400) faults.add('HTTP ' + response.status());
    });
    await page.goto(web + '/erp/workspace', { waitUntil: 'domcontentloaded', timeout: 90000 });
    await page
      .locator('input[name="module-search"]')
      .first()
      .waitFor({ state: 'attached', timeout: 90000 });
    let failures = 0;
    for (const [index, path] of paths.entries()) {
      const start = Date.now();
      preferenceReads.clear();
      try {
        await page.evaluate((target) => {
          history.pushState({ idx: (history.state?.idx ?? 0) + 1 }, '', target);
          dispatchEvent(new PopStateEvent('popstate', { state: history.state }));
        }, path);
        await page.waitForFunction(
          () =>
            document.querySelector('.erp-app main, .erp-page, [role=dialog] h2') &&
            !/^(Loading|Opening) [^\n]{1,90}…/m.test(document.body.innerText),
          undefined,
          { timeout: 45000 },
        );
        while (Date.now() - start < 650 || Date.now() - changed < 300 || pending.size) {
          if (Date.now() - start > 45000) {
            faults.add('requests did not settle (' + pending.size + ' pending)');
            break;
          }
          await delay(80);
        }
        const state = await page.evaluate(() => ({
          path: location.pathname,
          heading: Boolean(
            document
              .querySelector(
                'main h1, main h2, main [role=heading], .erp-page h1, [role=dialog] h2',
              )
              ?.textContent?.trim(),
          ),
          overflow: document.documentElement.scrollWidth - innerWidth,
          failed:
            /^(Unindexed or unsupported|This ERP page does not exist|Access required|[^\n]{0,25}workspace has this app off|Could not load |Something went wrong(?:$|[.!])|Page not found|Unable to load |We couldn't |An error occurred)/im.test(
              document.body.innerText,
            ),
        }));
        if (state.path !== (redirects.get(path) ?? path)) faults.add('unexpected redirect');
        if (!state.heading || state.failed) faults.add('missing heading or error view');
        if (state.overflow > 1) faults.add('horizontal overflow by ' + state.overflow + 'px');
      } catch (error) {
        faults.add(error.name);
      }
      if (faults.size) {
        failures++;
        console.error(width, path, [...faults].join(', '));
        faults.clear();
      }
      if ((index + 1) % 50 === 0) console.log(width, index + 1, 'of', paths.length, 'checked');
    }
    console.log(width, paths.length - failures, 'of', paths.length, 'routes passed');
    return failures;
  } finally {
    await context.close();
  }
}

const paths = await routes();
const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  console.log('Chrome', browser.version());
  const session = await browser.newContext();
  const web = await signIn(session);
  const storageState = await session.storageState();
  await session.close();
  for (const width of [1440, 390]) {
    if (await sweep(browser, paths, width, web, storageState)) process.exitCode = 1;
  }
} finally {
  await browser.close();
}
