import assert from 'node:assert/strict';
import test from 'node:test';
import { createCollector, isDatabaseTestSource, isMissingDatabaseSkip, parseShard, shardPackages } from './integrationTests.lib.mjs';

const packages = [
  { importPath: 'erp/http', weight: 100 },
  { importPath: 'erp/a', weight: 10 },
  { importPath: 'erp/b', weight: 9 },
  { importPath: 'erp/c', weight: 1 },
];

test('every package runs in exactly one shard', () => {
  const all = [1, 2, 3].flatMap((index) => shardPackages(packages, index, 3));
  assert.deepEqual(all.sort(), packages.map((pkg) => pkg.importPath).sort());
});

test('a heavy package does not share its shard while a lighter one is free', () => {
  assert.deepEqual(shardPackages(packages, 1, 3), ['erp/http']);
  assert.deepEqual(shardPackages(packages, 2, 3), ['erp/a']);
  assert.deepEqual(shardPackages(packages, 3, 3), ['erp/b', 'erp/c']);
});

test('the shard flag is checked', () => {
  assert.deepEqual(parseShard([]), { index: 1, total: 1 });
  assert.deepEqual(parseShard(['--shard=2/3']), { index: 2, total: 3 });
  for (const bad of ['--shard=0/3', '--shard=4/3', '--shard=x']) assert.throws(() => parseShard([bad]));
});

test('a skip for a missing database is told from any other skip', () => {
  for (const reason of [
    'x_test.go:3: set INTEGRATION_DATABASE_URL to a dedicated disposable database',
    'x_test.go:3: POS_TEST_DATABASE_URL is not set',
    'skipping test: unable to create pool (database unavailable): refused',
    'cannot create a scratch database (permission denied)',
  ]) {
    assert.equal(isMissingDatabaseSkip(reason), true, reason);
  }
  for (const reason of ['no tz database', 'OPENAPI_LIVE_BASE_URL not set', 'run make seed']) {
    assert.equal(isMissingDatabaseSkip(reason), false, reason);
  }
});

test('the collector counts tests, not packages, and keeps the skip reason', () => {
  const collector = createCollector();
  const event = (Action, Test, Output) => collector.add({ Package: 'erp/a', Action, Test, Output });
  event('output', 'TestSkips', '=== RUN   TestSkips\n');
  event('output', 'TestSkips', '    a_test.go:9: DATABASE_URL is not set\n');
  event('output', 'TestSkips', '2026/12/22 INFO worker.stopped\n');
  event('output', 'TestSkips', '--- SKIP: TestSkips (0.00s)\n');
  event('skip', 'TestSkips');
  event('output', 'TestFails', 'boom\n');
  event('fail', 'TestFails');
  event('pass', 'TestPasses');
  event('fail');
  assert.deepEqual(collector.counts, { pass: 1, fail: 1, skip: 1 });
  assert.deepEqual(collector.skips, [{ name: 'erp/a TestSkips', reason: 'a_test.go:9: DATABASE_URL is not set' }]);
  assert.deepEqual(collector.failures.map(({ name }) => name), ['erp/a TestFails', 'erp/a']);
});

test('database selection includes packages using shared Go test fixtures', () => {
  const sources = [
    '//go:build integration\npackage tests',
    '// Copyright\n//go:build linux && integration\npackage tests',
    'os.Getenv("OPENAPI_CONTRACT_DATABASE_URL")',
    'os.LookupEnv("DATABASE_URL")',
    'pool := testutil.OpenIntegrationPool(t, ctx)',
    'pool := fixtures.OpenReadCommittedIntegrationPool(t, ctx)',
    'url := testutil.RequireIntegrationDB(t)',
    'url := testutil.IntegrationDatabaseURL()',
    'pool := testutil.OpenIntegrationRLSBypassPool(t, ctx)',
    'pool := testutil.OpenIntegrationRLSDBPool(t, ctx)',
    'pool := testutil.OpenIntegrationRLSPool(t, ctx)',
    'url := testutil.IntegrationRLSDatabaseURL()',
    'cfg := testutil.IntegrationPoolConfigForDatabase(t, db)',
  ];
  for (const source of sources) assert.equal(isDatabaseTestSource(source), true, source);
  assert.equal(isDatabaseTestSource('testutil.NewMockRepository(t)'), false);
});
