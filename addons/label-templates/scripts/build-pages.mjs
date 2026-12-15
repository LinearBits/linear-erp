// Builds the static template gallery in preview/: an index of every template
// drawn with sample data, and one page per template with all of its themes.
import { cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import {
  ALL_TEMPLATES,
  LABEL_TEMPLATES,
  SPECIALTY_TEMPLATES,
  TEMPLATE_CATEGORIES,
  defaultSize,
} from '../dist/index.js';
import { renderLabel, sampleContext } from './render.mjs';
import { copyPreviewNotices, previewLinks } from '../../preview-notices.mjs';

const output = new URL('../preview/', import.meta.url);
const { version } = JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8'));
const today = new Date();

const escape = (value) =>
  String(value ?? '').replace(
    /[&<>"']/g,
    (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[char],
  );

function slug(id) {
  if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(id)) throw new Error(`Invalid template id: ${id}`);
  return id;
}

const mm = (value) => `${Number(value.toFixed(2))}`;
const sizeText = ({ widthMm, heightMm }) => `${mm(widthMm)} × ${mm(heightMm)} mm`;

const SECTIONS = [
  ...TEMPLATE_CATEGORIES.filter((category) => category.id !== 'all').map((category) => ({
    id: category.id,
    name: category.name,
    templates: ALL_TEMPLATES.filter(
      (template) =>
        template.category === category.id &&
        !LABEL_TEMPLATES.includes(template) &&
        !SPECIALTY_TEMPLATES.includes(template),
    ),
  })),
  { id: 'labels', name: 'Labels', templates: LABEL_TEMPLATES },
  { id: 'specialty', name: 'Specialty labels', templates: SPECIALTY_TEMPLATES },
];

const sectionOf = new Map(
  SECTIONS.flatMap((section) => section.templates.map((template) => [template.id, section])),
);
if (sectionOf.size !== ALL_TEMPLATES.length) throw new Error('A template is missing a section.');

function language(template) {
  if (template.rtl) return 'Arabic, right to left';
  const arabic =
    template.tags.includes('arabic') || template.defaults?.locale.toLowerCase().startsWith('ar-');
  return arabic ? 'Arabic and English' : 'English';
}

function render(template, theme, box) {
  const context = sampleContext(template, today);
  return renderLabel(
    template,
    theme,
    { size: defaultSize(template), ...context },
    { idPrefix: `${template.id}--${theme.id}`, title: `${template.name}, ${theme.name}`, box },
  );
}

const FONT_LINK =
  'https://fonts.googleapis.com/css2?family=Archivo+Black&family=Cairo:wght@400;700&family=Inter:ital,wght@0,400;0,700;1,400;1,700&family=Oswald:wght@400;700&display=swap';

function page({ title, root, body, filters = false }) {
  return `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>${escape(title)}</title>
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="stylesheet" href="${FONT_LINK}">
  <link rel="stylesheet" href="${root}style.css">
</head>
<body>
${body}
<footer class="masthead">${previewLinks(root)}</footer>
<script src="${root}refit.js" defer></script>
${filters ? `<script src="${root}filters.js" defer></script>` : ''}
</body>
</html>
`;
}

function card(template) {
  const size = defaultSize(template);
  const section = sectionOf.get(template.id);
  const search = [
    template.id,
    template.name,
    template.description,
    template.bestFor,
    ...template.tags,
    section.name,
  ]
    .join(' ')
    .toLowerCase();
  return `<li class="card" data-section="${section.id}" data-rtl="${template.rtl ? 'yes' : 'no'}" data-search="${escape(search)}">
  <a href="templates/${slug(template.id)}.html">
    <span class="thumb">${render(template, template.themes[0], { width: 240, height: 170 })}</span>
    <span class="card-name" dir="auto">${escape(template.name)}</span>
    <span class="card-meta"><code>${escape(template.id)}</code></span>
    <span class="card-meta">${sizeText(size)} · ${template.themes.length} theme${template.themes.length === 1 ? '' : 's'}${template.rtl ? ' · <span class="badge">RTL</span>' : ''}</span>
  </a>
</li>`;
}

function indexPage() {
  const themes = ALL_TEMPLATES.reduce((total, template) => total + template.themes.length, 0);
  const rtl = ALL_TEMPLATES.filter((template) => template.rtl).length;
  const chips = SECTIONS.map(
    (section) =>
      `<button type="button" class="chip" data-filter="${section.id}" aria-pressed="false">${escape(section.name)} <span>${section.templates.length}</span></button>`,
  ).join('');
  const sections = SECTIONS.map(
    (section) => `<section id="${section.id}" data-section-block="${section.id}">
  <h2>${escape(section.name)} <span class="count">${section.templates.length}</span></h2>
  <ul class="grid">
${section.templates.map(card).join('\n')}
  </ul>
</section>`,
  ).join('\n');
  const body = `<header class="masthead">
  <h1>Label templates</h1>
  <p><code>@linearbits/label-templates</code> ${escape(version)} · ${ALL_TEMPLATES.length} templates · ${themes} themes · ${rtl} right-to-left designs. Each design is drawn at its default stock with sample product data.</p>
  <div class="filters">
    <input id="search" type="search" placeholder="Search names, ids and tags" aria-label="Search templates">
    <div class="chips"><button type="button" class="chip" data-filter="all" aria-pressed="true">All <span>${ALL_TEMPLATES.length}</span></button>${chips}<button type="button" class="chip" data-filter="rtl" aria-pressed="false">Right to left <span>${rtl}</span></button></div>
    <p id="results" aria-live="polite"></p>
  </div>
</header>
<main>
${sections}
</main>`;
  return page({ title: 'Label templates', root: '', body, filters: true });
}

function templatePage(template) {
  const size = defaultSize(template);
  const { product, settings } = sampleContext(template, today);
  const rows = [
    ['Id', `<code>${escape(template.id)}</code>`],
    ['Section', escape(sectionOf.get(template.id).name)],
    ['Category', `<code>${escape(template.category)}</code>`],
    ['Opens on', `<code>${escape(template.defaultSizeId)}</code> · ${sizeText(size)}`],
    ['Suits', template.suitedSizes.map((category) => `<code>${escape(category)}</code>`).join(' ')],
    ['Smallest stock', template.minSizeMm ? sizeText(template.minSizeMm) : 'Any'],
    ['Language', escape(language(template))],
    ['Best for', `<span dir="auto">${escape(template.bestFor)}</span>`],
    [
      'Tags',
      template.tags.map((tag) => `<span class="tag" dir="auto">${escape(tag)}</span>`).join(' '),
    ],
    [
      'Sample data',
      template.defaults
        ? `${escape(settings.locale)} · ${escape(settings.currency)}${template.seedProduct ? ' · added to the project on use' : ''}`
        : `Gallery sample (${escape(settings.locale)} · ${escape(settings.currency)})`,
    ],
    [
      'Sample product',
      `<span dir="auto">${escape(product.nameAr && template.rtl ? product.nameAr : product.name)}</span>`,
    ],
  ];
  const figures = template.themes
    .map(
      (theme) => `<figure>
  <div class="stage">${render(template, theme, { width: 520, height: 420 })}</div>
  <figcaption><span dir="auto">${escape(theme.name)}</span> <code>${escape(theme.id)}</code>
    <span class="swatches">${['accent', 'accentInk', 'ink', 'muted', 'paper']
      .map(
        (key) =>
          `<span class="swatch" title="${key} ${escape(theme[key])}" style="background:${escape(theme[key])}"></span>`,
      )
      .join('')}</span></figcaption>
</figure>`,
    )
    .join('\n');
  const body = `<header class="masthead">
  <p><a href="../index.html">← All templates</a></p>
  <h1 dir="auto">${escape(template.name)}</h1>
  <p class="lede" dir="auto">${escape(template.description)}</p>
</header>
<main class="detail">
  <dl class="facts">${rows.map(([key, value]) => `<dt>${key}</dt><dd>${value}</dd>`).join('')}</dl>
  <div class="themes">
${figures}
  </div>
</main>`;
  return page({ title: `${template.name} · Label templates`, root: '../', body });
}

rmSync(output, { recursive: true, force: true });
mkdirSync(new URL('templates/', output), { recursive: true });
copyPreviewNotices(output);
for (const asset of ['style.css', 'refit.js', 'filters.js']) {
  cpSync(new URL(`gallery/${asset}`, import.meta.url), new URL(asset, output));
}
writeFileSync(new URL('index.html', output), indexPage());
for (const template of ALL_TEMPLATES) {
  writeFileSync(new URL(`templates/${slug(template.id)}.html`, output), templatePage(template));
}
console.log(`Wrote ${ALL_TEMPLATES.length} template pages and the index to preview/.`);
