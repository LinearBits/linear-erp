import assert from 'node:assert/strict';
import { test } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const LIGHT = '.erp-dev-tools.dt-cron {';
const DARK = '.dark .erp-dev-tools.dt-cron {';

function readCssBundle(filePath: string): string {
  return readFileSync(filePath, 'utf8').replace(
    /@import\s+['"](\.[^'"]+)['"]\s*;/g,
    (_, rel: string) => readCssBundle(resolve(dirname(filePath), rel)),
  );
}

const raw = readCssBundle(fileURLToPath(new URL('./cron.css', import.meta.url)));
/** Declarations only — prose in comments must not trip the checks below. */
const css = raw.replace(/\/\*[\s\S]*?\*\//g, '');

const hexToRgb = (hex: string): [number, number, number] => {
  const h = hex.replace('#', '').trim();
  const full =
    h.length === 3
      ? h
          .split('')
          .map((c) => c + c)
          .join('')
      : h;
  const [r = 0, g = 0, b = 0] = [0, 2, 4].map((i) => parseInt(full.slice(i, i + 2), 16));
  return [r, g, b];
};

const luminance = ([r, g, b]: [number, number, number]) => {
  const f = (v: number) => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
};

const ratio = (a: string | undefined, b: string | undefined) => {
  assert.ok(a && b, 'both tokens must be defined');
  const [l1, l2] = [luminance(hexToRgb(a)), luminance(hexToRgb(b))];
  const [hi, lo] = l1 > l2 ? [l1, l2] : [l2, l1];
  return (hi + 0.05) / (lo + 0.05);
};

/** Pull the token values out of a named block, e.g. the light or dark token block. */
function tokensIn(selector: string): Record<string, string> {
  const start = css.indexOf(selector);
  assert.ok(start !== -1, `missing block: ${selector}`);
  const open = css.indexOf('{', start);
  let depth = 0;
  let end = open;
  for (let i = open; i < css.length; i++) {
    if (css[i] === '{') depth++;
    if (css[i] === '}') {
      depth--;
      if (depth === 0) {
        end = i;
        break;
      }
    }
  }
  const block = css.slice(open, end);
  const out: Record<string, string> = {};
  for (const m of block.matchAll(/(--[\w-]+)\s*:\s*(#[0-9a-fA-F]{3,8})\s*;/g)) {
    if (m[1] && m[2]) out[m[1]] = m[2];
  }
  return out;
}

// Text needs 4.5:1 (WCAG 1.4.3); boundaries and graphical objects need 3:1 (1.4.11).
const TEXT_PAIRS: [string, string][] = [
  ['--text', '--surface'],
  ['--text-2', '--surface'],
  ['--text-3', '--surface'],
  ['--text-3', '--bg'],
  ['--accent', '--surface'],
  ['--accent-fg', '--accent'],
  ['--ok', '--surface'],
  ['--warn', '--surface'],
  ['--err', '--surface'],
];

const OBJECT_PAIRS: [string, string][] = [
  ['--border-control', '--surface'],
  ['--cell-1', '--cell-0'],
  ['--cell-5', '--cell-0'],
];

for (const [theme, block] of [
  ['dark', DARK],
  ['light', LIGHT],
] as const) {
  test(`${theme} theme meets WCAG AA on every token pair`, () => {
    const t = tokensIn(block);
    const fails: string[] = [];

    for (const [fg, bg] of TEXT_PAIRS) {
      const r = ratio(t[fg], t[bg]);
      if (r < 4.5) fails.push(`${fg} on ${bg} = ${r.toFixed(2)}:1 (needs 4.5)`);
    }
    for (const [fg, bg] of OBJECT_PAIRS) {
      const r = ratio(t[fg], t[bg]);
      if (r < 3) fails.push(`${fg} on ${bg} = ${r.toFixed(2)}:1 (needs 3)`);
    }
    assert.deepEqual(fails, [], `contrast failures in ${theme}:\n${fails.join('\n')}`);
  });

  test(`${theme} heat ramp increases monotonically`, () => {
    const t = tokensIn(block);
    const steps = [1, 2, 3, 4, 5].map((n) => ratio(t[`--cell-${n}`], t['--cell-0']));
    for (let i = 1; i < steps.length; i++) {
      assert.ok(
        (steps[i] ?? 0) > (steps[i - 1] ?? 0),
        `--cell-${i + 1} must read stronger than --cell-${i}: ${steps.join(', ')}`,
      );
    }
  });
}

test('both themes define the same token set', () => {
  const dark = Object.keys(tokensIn(DARK)).sort();
  const light = Object.keys(tokensIn(LIGHT)).sort();
  assert.deepEqual(dark, light, 'a token defined in one theme but not the other renders unthemed');
});

test('the embedded builder inherits host surfaces, text and control contrast', () => {
  const block = css.match(/:root\[data-theme\] \.erp-dev-tools\.dt-cron\s*\{([^}]+)\}/)?.[1];
  assert.ok(block);
  for (const token of [
    'bg',
    'surface',
    'surface-2',
    'text',
    'text-2',
    'text-3',
    'border-control',
  ]) {
    assert.ok(block.includes(`--${token}: inherit;`), `host --${token} must reach the builder`);
  }
  assert.match(block, /--accent-fg:\s*var\(--accent-contrast\)/);
});

test('hover cannot mask a copy result', () => {
  for (const selector of css.matchAll(/\.copy-btn(?:\.is-primary)?:hover([^{]+)\{/g)) {
    assert.match(selector[1] ?? '', /:not\([^)]*\.is-done[^)]*\.is-failed/);
  }
});

test('no colour is authored outside the token blocks', () => {
  // Everything after the dark token block is component CSS and must be token-driven.
  const lastRoot = css.lastIndexOf(DARK);
  assert.ok(lastRoot > 0, 'expected the dark token block');
  const bodyStart = css.indexOf('}', css.indexOf('--e-2', lastRoot));
  const body = css.slice(bodyStart);
  const hexes = [...body.matchAll(/#[0-9a-fA-F]{3,8}\b/g)].map((m) => m[0]);
  assert.deepEqual(hexes, [], `hex literals outside :root defeat theming: ${hexes.join(', ')}`);
});

test('no real text is rendered below the 12px floor', () => {
  const tooSmall: string[] = [];
  for (const m of css.matchAll(/font-size:\s*([\d.]+)(px|rem)/g)) {
    const px = m[2] === 'rem' ? Number(m[1]) * 16 : Number(m[1]);
    if (px < 12) tooSmall.push(m[0]);
  }
  assert.deepEqual(tooSmall, [], `below the 12px legibility floor: ${tooSmall.join(', ')}`);
});

test('nothing suppresses a focus ring', () => {
  // `outline: none` ties with the global :focus-visible rule on specificity and
  // wins on source order, silently deleting the indicator (WCAG 2.4.7).
  const kills = [...css.matchAll(/outline:\s*(none|0)\b/g)].map((m) => m[0]);
  assert.deepEqual(kills, [], `focus suppressed by: ${kills.join(', ')}`);
});

test('grid cells reserve outline for focus alone', () => {
  // .is-picked / .is-dom must not use outline, or they override the focus ring
  // on exactly the cells a keyboard user is moving through.
  for (const state of ['is-picked', 'is-dom', 'is-pulsing']) {
    const match = css.match(new RegExp(`\\.cell\\.${state}\\s*\\{([^}]*)\\}`));
    assert.ok(match, `missing .cell.${state}`);
    assert.doesNotMatch(match?.[1] ?? '', /outline/, `.cell.${state} must not claim outline`);
  }
  assert.match(css, /\.cell:focus-visible\s*\{[^}]*outline:/, 'cells need their own focus ring');
});

test('every token that is defined is actually used', () => {
  // An unused elevation token is how a shadow finds its way back onto a panel.
  const body = css.slice(css.indexOf('}', css.indexOf('--e-2')));
  const defined = new Set([...css.matchAll(/^\s*(--[\w-]+):/gm)].map((m) => m[1] ?? ''));
  const unused = [...defined].filter(
    (t) => !new RegExp(`var\\(${t}[,)]`).test(css) && !t.startsWith('--font-'),
  );
  assert.deepEqual(unused, [], `dead tokens: ${unused.join(', ')}`);
  assert.ok(body.length > 0);
});

test('radii stay on the five-stop scale', () => {
  const off = [...css.matchAll(/border-radius:\s*([^;]+);/g)]
    .map((m) => (m[1] ?? '').trim())
    .filter((v) => !/var\(--r-|inherit|50%|999px|^0$/.test(v));
  assert.deepEqual(off, [], `off-scale radii: ${off.join(', ')}`);
});

const sourceOf = (rel: string) =>
  readFileSync(fileURLToPath(new URL(rel, import.meta.url)), 'utf8').replace(
    /\/\/[^\n]*|\/\*[\s\S]*?\*\//g,
    '',
  );

test('nothing gates mounting on requestAnimationFrame', () => {
  // rAF never fires in a background tab, so anything gated on it stays unmounted
  // for a user who opened the page in a new tab — the canvas never appears and
  // the timezone never resolves. useMounted/useClockTick exist so this cannot
  // come back. (CronStudio keeps one rAF inside a keydown handler, where the tab
  // is necessarily focused; that is not a mount gate.)
  for (const rel of [
    './expression-canvas.tsx',
    './expression-graph.ts',
    './expression-nodes.tsx',
    './expression-canvas-slot.tsx',
    './use-mounted.ts',
  ]) {
    assert.doesNotMatch(sourceOf(rel), /requestAnimationFrame/, `${rel} must not gate on rAF`);
  }
  assert.match(sourceOf('./use-mounted.ts'), /useSyncExternalStore/);
  // The page's hydration-sensitive reads all go through the hook.
  assert.match(sourceOf('./CronStudio.tsx'), /useMounted\(\)/);
  assert.match(sourceOf('./expression-canvas-slot.tsx'), /useMounted\(\)/);
});

test('the expression canvas never stores a coordinate it did not derive', () => {
  const src = sourceOf('./expression-canvas.tsx');
  const graph = sourceOf('./expression-graph.ts');
  // `extent: 'parent'` clamps children into the parent's MEASURED box, which is
  // 0x0 before the first measurement — every node collapses onto the origin.
  for (const code of [src, graph]) {
    assert.doesNotMatch(
      code,
      /extent:\s*["']parent["']/,
      "extent:'parent' collapses unmeasured nested nodes",
    );
    // Nodes are placed from the text, so there is no coordinate table to go stale.
    assert.doesNotMatch(code, /Positions\s*=\s*\{/, 'no hardcoded position maps');
  }
  // React Flow drops positions and never measures without this pair.
  assert.match(src, /onNodesChange=\{onNodesChange\}/, 'controlled nodes need onNodesChange');
  // Without a node click handler React Flow sets pointer-events:none on nodes.
  assert.match(src, /onNodeClick=\{onNodeClick\}/, 'nodes are unclickable without onNodeClick');
});

test('mono type never carries letter-spacing', () => {
  // Negative tracking on a monospace face breaks the mirror alignment the editor depends on.
  const monoBlocks = [...css.matchAll(/--m-ls:\s*([^;]+);/g)].map((m) => (m[1] ?? '').trim());
  for (const v of monoBlocks) assert.equal(v, '0');
});

test('reduced motion stops animations, not just transitions', () => {
  const start = css.indexOf('@media (prefers-reduced-motion: reduce)');
  assert.ok(start > 0);
  const block = css.slice(start, start + 400);
  for (const prop of [
    'animation-duration',
    'animation-iteration-count',
    'transition-duration',
    'scroll-behavior',
  ]) {
    assert.match(block, new RegExp(prop.replace('-', '-')), `reduced motion must reset ${prop}`);
  }
});
