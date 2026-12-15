// Builds the static catalog preview in preview/index.html for @linearbits/locale-egypt.
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { locale } from '../dist/index.js';
import { copyPreviewNotices, previewLinks } from '../../preview-notices.mjs';

const output = new URL('../preview/', import.meta.url);
const pkg = JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8'));

const esc = (value) =>
  String(value ?? '').replace(
    /[&<>"']/g,
    (ch) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[ch],
  );

const formatEgp = (amount) => `${Number(amount).toLocaleString('en-US')} ${locale.currency}`;

const byCode = new Map(locale.accounts.map((a) => [a.code, a]));

const accountRows = locale.accounts
  .map(
    (a) => `        <tr>
          <td><code>${esc(a.code)}</code></td>
          <td>${esc(a.nameEn)}</td>
          <td dir="rtl" lang="ar">${esc(a.nameAr)}</td>
          <td><span class="tag">${esc(a.type)}</span></td>
          <td><code>${esc(a.subtype)}</code></td>
          <td>${a.system ? 'Yes' : 'No'}</td>
          <td>${a.parent ? `<code>${esc(a.parent)}</code>` : '—'}</td>
        </tr>`,
  )
  .join('\n');

const postingRows = locale.postingAccounts
  .map(({ symbol, code }) => {
    const acct = byCode.get(code);
    return `        <tr>
          <td><code>${esc(symbol)}</code></td>
          <td><code>${esc(code)}</code></td>
          <td>${esc(acct?.nameEn ?? '')}</td>
          <td dir="rtl" lang="ar">${esc(acct?.nameAr ?? '')}</td>
          <td><span class="tag">${esc(acct?.type ?? '')}</span></td>
        </tr>`;
  })
  .join('\n');

const taxZoneCards = locale.taxZones
  .map(
    (zone) => `      <article class="card">
        <h3>${esc(zone.name)} ${zone.isDefault ? '<span class="badge">Default</span>' : ''}</h3>
        <p class="muted">ID: <code>${esc(zone.id)}</code> · Country: <code>${esc(zone.countryCode)}</code></p>
        <p>${esc(zone.description)}</p>
        <table>
          <thead><tr><th>Code</th><th>Rule</th><th>Rate</th></tr></thead>
          <tbody>
${zone.rules
  .map(
    (rule) =>
      `            <tr><td><code>${esc(rule.code)}</code></td><td>${esc(rule.name)}</td><td>${esc(rule.rate)}%</td></tr>`,
  )
  .join('\n')}
          </tbody>
        </table>
      </article>`,
  )
  .join('\n');

const payrollRows = locale.payrollBrackets
  .map(
    (b) => `        <tr>
          <td>${esc(b.name)}</td>
          <td>${esc(formatEgp(b.from))}</td>
          <td>${b.upTo === null ? 'No upper limit' : esc(formatEgp(b.upTo))}</td>
          <td><strong>${esc(b.rate)}%</strong></td>
        </tr>`,
  )
  .join('\n');

const html = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Egypt Localization (${esc(locale.currency)}) — LinearBits Add-ons</title>
  <style>
    :root {
      color-scheme: light dark;
      --bg: #f8fafc;
      --surface: #ffffff;
      --border: #e2e8f0;
      --text: #0f172a;
      --muted: #475569;
      --accent: #0f766e;
    }
    @media (prefers-color-scheme: dark) {
      :root {
        --bg: #0b1120;
        --surface: #111827;
        --border: #1e293b;
        --text: #f8fafc;
        --muted: #94a3b8;
        --accent: #2dd4bf;
      }
    }
    * { box-sizing: border-box; }
    body { margin: 0; font-family: ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; background: var(--bg); color: var(--text); line-height: 1.5; }
    main { max-width: 1120px; margin: 0 auto; padding: 2rem 1.25rem 4rem; }
    nav { display: flex; flex-wrap: wrap; gap: 0.75rem; margin-bottom: 1.5rem; font-size: 0.9rem; }
    nav a { color: var(--accent); text-decoration: none; }
    nav a:hover { text-decoration: underline; }
    h1 { margin: 0 0 0.4rem; font-size: clamp(1.6rem, 3vw, 2.2rem); }
    h2 { margin: 2.25rem 0 0.75rem; font-size: 1.25rem; }
    h3 { margin: 0 0 0.4rem; font-size: 1.05rem; }
    .muted { color: var(--muted); }
    .stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); gap: 0.9rem; margin: 1.25rem 0 2rem; }
    .stat, .card { background: var(--surface); border: 1px solid var(--border); border-radius: 12px; padding: 1rem 1.1rem; }
    .stat strong { display: block; font-size: 1.4rem; }
    .table-wrap { overflow-x: auto; background: var(--surface); border: 1px solid var(--border); border-radius: 12px; }
    table { width: 100%; border-collapse: collapse; font-size: 0.9rem; }
    th, td { text-align: left; padding: 0.6rem 0.85rem; border-bottom: 1px solid var(--border); }
    th { font-size: 0.78rem; text-transform: uppercase; letter-spacing: 0.04em; color: var(--muted); }
    tbody tr:last-child td { border-bottom: none; }
    .tag, .badge { display: inline-block; font-size: 0.74rem; padding: 0.14rem 0.5rem; border-radius: 999px; border: 1px solid var(--border); }
    .badge { border-color: var(--accent); color: var(--accent); margin-left: 0.4rem; }
  </style>
</head>
<body>
  <main>
    <nav>
      <a href="../index.html">← All Add-ons</a>
      <a href="#accounts">Chart of Accounts</a>
      <a href="#posting">Posting Map</a>
      <a href="#tax-payroll">VAT &amp; Payroll</a>
      ${previewLinks()}
    </nav>
    <header>
      <h1>${esc(locale.name)} Localization (${esc(locale.currency)})</h1>
      <p class="muted"><code>${esc(pkg.name)}</code> v${esc(pkg.version)} · target module: <code>${esc(pkg.linearbits.targetModule)}</code></p>
    </header>

    <section class="stats">
      <div class="stat"><span class="muted">Accounts</span><strong>${locale.accounts.length}</strong></div>
      <div class="stat"><span class="muted">Posting Symbols</span><strong>${locale.postingAccounts.length}</strong></div>
      <div class="stat"><span class="muted">Tax Zones</span><strong>${locale.taxZones.length}</strong></div>
      <div class="stat"><span class="muted">Payroll Bands</span><strong>${locale.payrollBrackets.length}</strong></div>
    </section>

    <section id="accounts">
      <h2>Chart of Accounts</h2>
      <div class="table-wrap">
        <table>
          <thead>
            <tr><th>Code</th><th>English</th><th>Arabic</th><th>Type</th><th>Subtype</th><th>System</th><th>Parent</th></tr>
          </thead>
          <tbody>
${accountRows}
          </tbody>
        </table>
      </div>
    </section>

    <section id="posting">
      <h2>Posting Symbol Map</h2>
      <div class="table-wrap">
        <table>
          <thead>
            <tr><th>Symbol</th><th>Code</th><th>English</th><th>Arabic</th><th>Type</th></tr>
          </thead>
          <tbody>
${postingRows}
          </tbody>
        </table>
      </div>
    </section>

    <section id="tax-payroll">
      <h2>VAT Tax Zones</h2>
${taxZoneCards}

      <h2>Payroll Income-Tax Brackets</h2>
      <div class="table-wrap">
        <table>
          <thead>
            <tr><th>Band</th><th>From</th><th>Up To</th><th>Rate</th></tr>
          </thead>
          <tbody>
${payrollRows}
          </tbody>
        </table>
      </div>
    </section>
  </main>
</body>
</html>
`;

rmSync(output, { recursive: true, force: true });
mkdirSync(output, { recursive: true });
copyPreviewNotices(output);
writeFileSync(new URL('index.html', output), html, 'utf8');
