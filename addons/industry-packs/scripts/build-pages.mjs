// Builds the static catalog preview in preview/index.html for @linearbits/industry-packs.
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { catalog } from '../dist/index.js';
import { copyPreviewNotices, previewLinks } from '../../preview-notices.mjs';

const output = new URL('../preview/', import.meta.url);
const pkg = JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8'));

const esc = (value) =>
  String(value ?? '').replace(
    /[&<>"']/g,
    (ch) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[ch],
  );

const bundlesById = new Map(catalog.bundles.map((b) => [b.id, b]));

const packCards = catalog.packs
  .map((pack) => {
    const industries = pack.industries.map((ind) => `<span class="tag">${esc(ind)}</span>`).join(' ');
    const modules = pack.requiredModules.map((mod) => `<code>${esc(mod)}</code>`).join(', ');
    const bundles = pack.bundleIds
      .map((id) => {
        const bundle = bundlesById.get(id);
        return `<li><a href="#bundle-${esc(id)}"><code>${esc(id)}</code></a> — ${esc(bundle?.name ?? '')}</li>`;
      })
      .join('\n          ');

    return `      <article class="card">
        <div class="card-head">
          <h3>${esc(pack.name)}</h3>
          <code>${esc(pack.id)}</code>
        </div>
        <p>${esc(pack.description)}</p>
        <p class="muted"><strong>Industries:</strong> ${industries}</p>
        <p class="muted"><strong>Required apps:</strong> ${modules}</p>
        <div>
          <strong>Bundles (${pack.bundleIds.length})</strong>
          <ul>
          ${bundles}
          </ul>
        </div>
      </article>`;
  })
  .join('\n');

const bundleRows = catalog.bundles
  .map((bundle) => {
    let detail = '';
    if (bundle.kind === 'receipt_template') {
      const r = bundle.receipt;
      detail = `Paper ${esc(r.paperSize)} · font ${esc(r.fontSize)} · logo:${r.showCompanyLogo ? 'on' : 'off'} barcode:${r.showBarcode ? 'on' : 'off'} customer:${r.showCustomerInfo ? 'on' : 'off'} cashier:${r.showCashierName ? 'on' : 'off'}`;
    } else if (bundle.kind === 'workflow') {
      detail = `Template: <code>${esc(bundle.template)}</code>`;
    } else {
      detail = `Rule: <code>${esc(bundle.logicKey)}</code> · template: <code>${esc(bundle.template)}</code>`;
    }
    return `        <tr id="bundle-${esc(bundle.id)}">
          <td><code>${esc(bundle.id)}</code></td>
          <td><span class="tag">${esc(bundle.kind)}</span></td>
          <td><strong>${esc(bundle.name)}</strong><div class="muted">${esc(bundle.description)}</div></td>
          <td>${detail}</td>
        </tr>`;
  })
  .join('\n');

const html = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>ERP Industry Starter Packs — LinearBits Add-ons</title>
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
    nav a, ul a { color: var(--accent); text-decoration: none; }
    nav a:hover, ul a:hover { text-decoration: underline; }
    h1 { margin: 0 0 0.4rem; font-size: clamp(1.6rem, 3vw, 2.2rem); }
    h2 { margin: 2.25rem 0 0.75rem; font-size: 1.25rem; }
    h3 { margin: 0; font-size: 1.1rem; }
    .muted { color: var(--muted); font-size: 0.9rem; }
    .stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 0.9rem; margin: 1.25rem 0 2rem; }
    .stat, .card { background: var(--surface); border: 1px solid var(--border); border-radius: 12px; padding: 1rem 1.1rem; }
    .stat strong { display: block; font-size: 1.4rem; }
    .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(310px, 1fr)); gap: 1rem; }
    .card-head { display: flex; justify-content: space-between; align-items: baseline; gap: 0.5rem; flex-wrap: wrap; }
    .card ul { margin: 0.4rem 0 0; padding-left: 1.15rem; font-size: 0.88rem; }
    .table-wrap { overflow-x: auto; background: var(--surface); border: 1px solid var(--border); border-radius: 12px; }
    table { width: 100%; border-collapse: collapse; font-size: 0.9rem; }
    th, td { text-align: left; padding: 0.65rem 0.85rem; border-bottom: 1px solid var(--border); vertical-align: top; }
    th { font-size: 0.78rem; text-transform: uppercase; letter-spacing: 0.04em; color: var(--muted); }
    tbody tr:last-child td { border-bottom: none; }
    .tag { display: inline-block; font-size: 0.74rem; padding: 0.14rem 0.5rem; border-radius: 999px; border: 1px solid var(--border); }
  </style>
</head>
<body>
  <main>
    <nav>
      <a href="../index.html">← All Add-ons</a>
      <a href="#packs">Starter Packs</a>
      <a href="#bundles">Bundles &amp; Rules</a>
      ${previewLinks()}
    </nav>
    <header>
      <h1>ERP Industry Starter Packs</h1>
      <p class="muted"><code>${esc(pkg.name)}</code> v${esc(catalog.version)} · target module: <code>${esc(pkg.linearbits.targetModule)}</code></p>
    </header>

    <section class="stats">
      <div class="stat"><span class="muted">Starter Packs</span><strong>${catalog.packs.length}</strong></div>
      <div class="stat"><span class="muted">Bundles</span><strong>${catalog.bundles.length}</strong></div>
      <div class="stat"><span class="muted">Catalog Version</span><strong>v${esc(catalog.version)}</strong></div>
    </section>

    <section id="packs">
      <h2>Starter Packs</h2>
      <div class="grid">
${packCards}
      </div>
    </section>

    <section id="bundles">
      <h2>Bundles &amp; Rules</h2>
      <div class="table-wrap">
        <table>
          <thead>
            <tr><th>Bundle ID</th><th>Kind</th><th>Description</th><th>Configuration</th></tr>
          </thead>
          <tbody>
${bundleRows}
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
