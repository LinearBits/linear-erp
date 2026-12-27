import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { bundlePreview, catalog, packNextSteps, receiptParts } from '../dist/index.js';

const erp = JSON.parse(
  readFileSync(new URL('./fixtures/erp-catalog.json', import.meta.url), 'utf8'),
);
const pkg = JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8'));
const KINDS = new Set(['receipt_template', 'workflow', 'logic']);
const unique = (values) => new Set(values).size === values.length;

test('ids are unique and stable-looking', () => {
  assert.ok(unique(catalog.packs.map((p) => p.id)), 'duplicate pack id');
  assert.ok(unique(catalog.bundles.map((b) => b.id)), 'duplicate bundle id');
  for (const p of catalog.packs) assert.match(p.id, /^pack\.[a-z]+$/);
  for (const b of catalog.bundles) assert.match(b.id, /^[a-z]+(\.[a-z0-9]+)+$/);
});

test('every pack names its industries, apps the ERP has, and bundles that exist', () => {
  const bundleIds = new Set(catalog.bundles.map((b) => b.id));
  const used = new Set();
  for (const p of catalog.packs) {
    assert.ok(p.name.trim() && p.description.trim(), `${p.id} text`);
    assert.ok(p.industries.length > 0, `${p.id} industries`);
    assert.ok(p.requiredModules.length > 0 && unique(p.requiredModules), `${p.id} modules`);
    for (const m of p.requiredModules)
      assert.ok(erp.plugins.includes(m), `${p.id} names unknown app ${m}`);
    assert.ok(p.bundleIds.length > 0 && unique(p.bundleIds), `${p.id} bundles`);
    for (const id of p.bundleIds) {
      assert.ok(bundleIds.has(id), `${p.id} names missing bundle ${id}`);
      used.add(id);
    }
  }
  assert.deepEqual(
    [...bundleIds].filter((id) => !used.has(id)),
    [],
    'a bundle no pack uses',
  );
});

test('every bundle is a kind the ERP creates, with content it accepts', () => {
  for (const b of catalog.bundles) {
    assert.ok(KINDS.has(b.kind), `${b.id} kind ${b.kind}`);
    assert.ok(b.name.trim() && b.description.trim(), `${b.id} text`);
    if (b.kind === 'receipt_template') {
      assert.ok(erp.receiptPaperSizes.includes(b.receipt.paperSize), `${b.id} paper size`);
      assert.ok(erp.receiptFontSizes.includes(b.receipt.fontSize), `${b.id} font size`);
      for (const key of ['showCompanyLogo', 'showBarcode', 'showCustomerInfo', 'showCashierName']) {
        assert.equal(typeof b.receipt[key], 'boolean', `${b.id} ${key}`);
      }
    } else if (b.kind === 'workflow') {
      assert.ok(
        b.template in erp.workflowTemplates,
        `${b.id} names unknown workflow template ${b.template}`,
      );
    } else {
      assert.equal(
        erp.logicTemplates[b.template],
        b.logicKey,
        `${b.id} template ${b.template} is not a ${b.logicKey} template`,
      );
    }
  }
});

test('a pack turns on the app each of its bundles works for', () => {
  const app = (b) =>
    b.kind === 'receipt_template'
      ? 'sales'
      : b.kind === 'workflow'
        ? erp.workflowTemplates[b.template]
        : b.logicKey.split('.')[0];
  const byId = new Map(catalog.bundles.map((b) => [b.id, b]));
  for (const p of catalog.packs) {
    for (const id of p.bundleIds) {
      const needs = app(byId.get(id));
      assert.ok(
        erp.plugins.includes(needs),
        `${id} works for ${needs}, which the ERP has no app for`,
      );
      assert.ok(p.requiredModules.includes(needs), `${p.id} installs ${id} without ${needs}`);
    }
  }
});

test('every bundle can be read before it is applied', () => {
  for (const b of catalog.bundles) {
    const preview = bundlePreview(b.id);
    assert.ok(preview?.when.endsWith('.'), `${b.id} says when`);
    assert.ok(
      preview.does.length > 0 && preview.does.every((line) => line.endsWith('.')),
      `${b.id} says what`,
    );
    assert.ok(preview.arrives.endsWith('.'), `${b.id} says how it arrives`);
    assert.equal(preview.receipt !== undefined, b.kind === 'receipt_template', `${b.id} receipt`);
  }
  assert.equal(bundlePreview('wf.unknown'), null);
});

test('a receipt preview follows the template, from top to bottom', () => {
  const { receipt } = catalog.bundles.find((b) => b.id === 'doc.receipt.compact');
  assert.deepEqual(receiptParts(receipt), [
    'Your company name and address',
    'Served by: the cashier',
    'Items, totals and payment',
    'Thank you. See you soon.',
    'Barcode',
  ]);
  assert.deepEqual(
    receiptParts({ ...receipt, headerText: 'Corner shop', showBarcode: false }).slice(0, 1),
    ['Corner shop'],
  );
});

test('a pack lists only the steps its bundles leave to do', () => {
  const step = (id) => packNextSteps(catalog.packs.find((p) => p.id === id));
  assert.equal(step('pack.retail').length, 3);
  assert.equal(step('pack.team').length, 1);
});

// The reviewed catalog: the packs and bundles the ERP embeds.
// A change to a pack or bundle updates it in the same commit, so the change
// shows in review.
const snapshot = JSON.parse(
  readFileSync(new URL('./fixtures/catalog-snapshot.json', import.meta.url), 'utf8'),
);

test('dist/packs.json is the reviewed catalog, at the package version', () => {
  const { version, ...published } = JSON.parse(
    readFileSync(new URL('../dist/packs.json', import.meta.url), 'utf8'),
  );
  assert.equal(version, pkg.version);
  assert.deepEqual(published, snapshot);
});
