import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';

function fixture(t, inventory = { Use: [{ DiskPath: '.' }, { DiskPath: './feature' }] }) {
  const root = mkdtempSync(path.join(tmpdir(), 'erp-module-runner-'));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  for (const dir of ['scripts', 'bin', 'feature']) mkdirSync(path.join(root, dir));
  copyFileSync(new URL('./for-each-module.sh', import.meta.url), path.join(root, 'scripts/for-each-module.sh'));
  writeFileSync(path.join(root, 'go.work'), 'go 1.26.6\nuse .\n');
  writeFileSync(path.join(root, 'go.mod'), 'module example.test/root\n');
  writeFileSync(path.join(root, 'feature/go.mod'), 'module example.test/feature\n');
  writeFileSync(path.join(root, 'inventory.json'), JSON.stringify(inventory));
  writeFileSync(path.join(root, 'bin/go'), '#!/bin/sh\ncat "$FIXTURE_ROOT/inventory.json"\nexit "${ENUM_EXIT:-0}"\n', { mode: 0o755 });
  writeFileSync(path.join(root, 'bin/check'), '#!/bin/sh\nprintf "%s:%s\\n" "$PWD" "${CHECK_FLAG:-unset}" >> "$FIXTURE_ROOT/calls"\n[ "$PWD" != "$FAIL_DIR" ]\n', { mode: 0o755 });
  return {
    root,
    run(args = ['check'], extra = {}) {
      return spawnSync('bash', [path.join(root, 'scripts/for-each-module.sh'), ...args], {
        encoding: 'utf8',
        env: { ...process.env, PATH: `${root}/bin:${process.env.PATH}`, FIXTURE_ROOT: root, ...extra },
      });
    },
    calls() {
      try { return readFileSync(path.join(root, 'calls'), 'utf8').trim().split('\n'); }
      catch { return []; }
    },
  };
}

test('runs every module once and forwards leading environment assignments', (t) => {
  const f = fixture(t);
  assert.equal(f.run(['CHECK_FLAG=enabled', 'check']).status, 0);
  assert.deepEqual(f.calls(), [`${f.root}:enabled`, `${f.root}/feature:enabled`]);
});

test('reports failures while still running remaining modules', (t) => {
  const f = fixture(t);
  const result = f.run(['check'], { FAIL_DIR: f.root });
  assert.equal(result.status, 1);
  assert.equal(f.calls().length, 2);
  assert.match(result.stdout, /FAILED modules/);
});

for (const [name, inventory] of [
  ['empty inventory', { Use: [] }],
  ['missing inventory', {}],
  ['missing directory', { Use: [{ DiskPath: './missing' }] }],
  ['empty module path', { Use: [{ DiskPath: '' }] }],
]) {
  test(`rejects ${name}`, (t) => {
    const f = fixture(t, inventory);
    assert.notEqual(f.run().status, 0);
    assert.deepEqual(f.calls(), []);
  });
}

test('rejects enumeration failure even if stdout contains valid JSON', (t) => {
  const f = fixture(t);
  assert.notEqual(f.run(['check'], { ENUM_EXIT: '1' }).status, 0);
  assert.deepEqual(f.calls(), []);
});

test('rejects malformed enumeration output', (t) => {
  const f = fixture(t);
  writeFileSync(path.join(f.root, 'inventory.json'), 'not json');
  assert.notEqual(f.run().status, 0);
  assert.deepEqual(f.calls(), []);
});

test('rejects a module directory without go.mod', (t) => {
  const f = fixture(t, { Use: [{ DiskPath: './feature' }] });
  rmSync(path.join(f.root, 'feature/go.mod'));
  assert.notEqual(f.run().status, 0);
  assert.deepEqual(f.calls(), []);
});

test('rejects environment assignments without a command', (t) => {
  const f = fixture(t);
  assert.notEqual(f.run(['CHECK_FLAG=enabled']).status, 0);
  assert.deepEqual(f.calls(), []);
});

test('supports absolute workspace module paths', (t) => {
  const f = fixture(t);
  writeFileSync(path.join(f.root, 'inventory.json'), JSON.stringify({ Use: [{ DiskPath: `${f.root}/feature` }] }));
  assert.equal(f.run().status, 0);
  assert.deepEqual(f.calls(), [`${f.root}/feature:unset`]);
});
