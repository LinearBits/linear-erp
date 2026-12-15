import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { locale } from '../dist/index.js';

const engine = JSON.parse(readFileSync(new URL('./fixtures/erp-posting-engine.json', import.meta.url), 'utf8'));
const TYPES = new Set(['asset', 'liability', 'equity', 'revenue', 'expense']);
const ARABIC = /[؀-ۿ]/;

test('the pack is Egypt in EGP', () => {
  assert.equal(locale.id, 'eg');
  assert.equal(locale.country, 'EG');
  assert.equal(locale.currency, 'EGP');
});

test('account codes are unique numeric codes in ascending order', () => {
  const codes = locale.accounts.map((account) => account.code);
  assert.equal(new Set(codes).size, codes.length, 'duplicate account code');
  for (const code of codes) assert.match(code, /^\d{4}$/);
  assert.deepEqual(codes, [...codes].sort());
});

test('every account is named in English and Arabic and has a known type', () => {
  for (const account of locale.accounts) {
    assert.ok(account.nameEn.trim() && !ARABIC.test(account.nameEn), `${account.code} English name`);
    assert.ok(ARABIC.test(account.nameAr) && !/[A-Za-z]/.test(account.nameAr), `${account.code} Arabic name`);
    assert.ok(TYPES.has(account.type), `${account.code} type ${account.type}`);
    assert.match(account.subtype, /^[a-z_]+$/, `${account.code} subtype`);
    assert.equal(typeof account.system, 'boolean');
  }
});

test('the chart has a system account of every subtype the posting engine needs', () => {
  const systemSubtypes = new Set(locale.accounts.filter((a) => a.system).map((a) => a.subtype));
  const missing = engine.requiredSubtypes.filter((subtype) => !systemSubtypes.has(subtype));
  assert.deepEqual(missing, []);
});

test('every posting symbol maps once to an account of the type it needs', () => {
  const byCode = new Map(locale.accounts.map((account) => [account.code, account]));
  const symbols = locale.postingAccounts.map((entry) => entry.symbol);
  assert.equal(new Set(symbols).size, symbols.length, 'a symbol is mapped twice');
  assert.deepEqual([...symbols].sort(), Object.keys(engine.postingSymbols).sort());
  for (const { symbol, code } of locale.postingAccounts) {
    const account = byCode.get(code);
    assert.ok(account, `${symbol} maps to missing account ${code}`);
    assert.equal(account.type, engine.postingSymbols[symbol], `${symbol} maps to ${code}`);
  }
});

test('one default tax zone, in Egypt, with valid rules', () => {
  assert.equal(locale.taxZones.filter((zone) => zone.isDefault).length, 1);
  assert.equal(new Set(locale.taxZones.map((zone) => zone.id)).size, locale.taxZones.length);
  for (const zone of locale.taxZones) {
    assert.equal(zone.countryCode, locale.country);
    assert.ok(zone.name && zone.description);
    const codes = zone.rules.map((rule) => rule.code);
    assert.equal(new Set(codes).size, codes.length, `${zone.id} repeats a rule code`);
    for (const rule of zone.rules) {
      assert.ok(rule.name && rule.code);
      assert.ok(rule.rate > 0 && rule.rate < 100, `${rule.code} rate ${rule.rate}`);
    }
  }
});

test('payroll brackets ascend contiguously from zero to one open top band', () => {
  const brackets = locale.payrollBrackets;
  assert.ok(brackets.length > 0);
  assert.equal(brackets[0].from, 0);
  brackets.forEach((bracket, i) => {
    assert.ok(bracket.name.trim(), `bracket ${i} name`);
    assert.ok(bracket.rate >= 0 && bracket.rate <= 100, `${bracket.name} rate`);
    if (i > 0) assert.equal(bracket.from, brackets[i - 1].upTo, `${bracket.name} does not start where the band below ends`);
    if (i < brackets.length - 1) {
      assert.ok(bracket.upTo !== null && bracket.upTo > bracket.from, `${bracket.name} bounds`);
    } else {
      assert.equal(bracket.upTo, null, 'the top band must have no upper bound');
    }
  });
});

// The published JSON against the Egyptian companies' books in the ERP seed
// data, which the pack's values come from. README.md lists the differences
// these tests allow under Needs review.
const published = JSON.parse(readFileSync(new URL('../dist/locale.json', import.meta.url), 'utf8'));
const books = JSON.parse(readFileSync(new URL('./fixtures/erp-seed-egypt.json', import.meta.url), 'utf8'));

/** Accounts whose name leaves out what the books' name says: 2200 drops the VAT rate. */
const RENAMED = new Set(['2200']);

test('dist/locale.json matches the JavaScript export', () => {
  assert.deepEqual(published, locale);
});

test("dist/locale.json has the books' chart, account for account", () => {
  assert.deepEqual(published.accounts.map((account) => account.code), books.accounts.map(([code]) => code));
  books.accounts.forEach(([code, name, type, subtype, system, parent], i) => {
    const account = published.accounts[i];
    assert.deepEqual(
      [account.type, account.subtype, account.system, account.parent],
      [type, subtype, system, parent],
      code,
    );
    if (RENAMED.has(code)) return;
    // The books name an account `Arabic - English`, or in English only where
    // the pack translated the Arabic.
    const names = [`${account.nameAr} - ${account.nameEn}`, account.nameEn];
    assert.ok(names.includes(name), `${code} is "${name}" in the books`);
  });
});

test("dist/locale.json books each posting symbol to the books' account", () => {
  assert.deepEqual(
    Object.fromEntries(published.postingAccounts.map(({ symbol, code }) => [symbol, code])),
    books.postingAccounts,
  );
});

test("dist/locale.json has the books' default tax zone and payroll table", () => {
  // The VAT rule comes from the ERP's country defaults: the books charge none.
  const zones = published.taxZones.map(({ rules, id, ...zone }) => zone);
  assert.deepEqual(zones, books.taxZones.map(({ rules, ...zone }) => zone));
  assert.deepEqual(
    published.payrollBrackets.map(({ name, upTo, rate }) => [name, upTo, rate]),
    books.payrollBrackets,
  );
});
