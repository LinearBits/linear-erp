#!/usr/bin/env node
// Runs the backend tests that need PostgreSQL (the `integration` build tag)
// against INTEGRATION_DATABASE_URL, a migrated disposable database. A test that
// skips because it found no database fails the run: it proved nothing.
//
//   node scripts/integration-tests.mjs [--shard=1/3] [package ...]
//
// See docs/DEVELOPMENT.md, "Local PostgreSQL tests".
import { spawn, spawnSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { createInterface } from 'node:readline';
import { fileURLToPath } from 'node:url';
import { createCollector, isMissingDatabaseSkip, parseShard, shardPackages } from './integrationTests.lib.mjs';

const backend = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'backend');
const args = process.argv.slice(2);
const shard = parseShard(args);
const patterns = args.filter((arg) => !arg.startsWith('--'));

const databaseURL = process.env.INTEGRATION_DATABASE_URL?.trim();
if (!databaseURL && !process.env.OPENAPI_CONTRACT_DATABASE_URL && !process.env.CI) {
  const runner = fileURLToPath(new URL('./with-test-db.py', import.meta.url));
  const run = spawnSync(runner, ['--', process.execPath, ...process.argv.slice(1)], {
    stdio: 'inherit',
  });
  if (run.error) console.error(run.error.message);
  process.exit(run.status ?? 1);
}
if (!databaseURL) {
  console.error('Set INTEGRATION_DATABASE_URL to a migrated, disposable database.');
  process.exit(2);
}

const env = {
  ...process.env,
  GOWORK: 'off',
  DATABASE_URL: databaseURL,
  OWNER_DATABASE_URL: databaseURL,
  POS_TEST_DATABASE_URL: databaseURL,
  LOYALTY_TEST_DATABASE_URL: databaseURL,
  PURCHASING_TEST_DATABASE_URL: databaseURL,
  APP_ENCRYPTION_KEY: process.env.APP_ENCRYPTION_KEY || randomBytes(32).toString('hex'),
  JWT_SECRET: process.env.JWT_SECRET || randomBytes(32).toString('hex'),
};

function databasePackages() {
  const format = '{{.ImportPath}}\t{{.Dir}}\t{{range .TestGoFiles}}{{.}} {{end}}{{range .XTestGoFiles}}{{.}} {{end}}';
  const list = spawnSync(
    'go',
    ['list', '-tags', 'integration', '-f', format, ...(patterns.length > 0 ? patterns : ['./...'])],
    { cwd: backend, env, encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'] },
  );
  if (list.status !== 0) process.exit(list.status ?? 1);
  return list.stdout
    .trim()
    .split('\n')
    .map((line) => {
      const [importPath, dir, files] = line.split('\t');
      const weight = (files ?? '')
        .split(' ')
        .filter(Boolean)
        .filter((file) => {
          const source = readFileSync(path.join(dir, file), 'utf8');
          return source.startsWith('//go:build integration') || /Getenv\("[A-Z_]*DATABASE_URL"\)/.test(source);
        }).length;
      return { importPath, weight };
    })
    .filter((pkg) => pkg.weight > 0);
}

const packages = shardPackages(databasePackages(), shard.index, shard.total);
if (packages.length === 0) {
  console.error('No package with database tests matched.');
  process.exit(1);
}
console.log(`Shard ${shard.index}/${shard.total}: ${packages.length} packages, schema: erp`);

// Vet reads the tagged files no other step compiles, and builds what the tests
// import in parallel: `go test -p 1` would build it one package at a time.
const vet = spawnSync('go', ['vet', '-tags', 'integration', ...packages], { cwd: backend, env, stdio: 'inherit' });
if (vet.status !== 0) process.exit(vet.status ?? 1);

// One package at a time: they share the database.
const test = spawn('go', ['test', '-json', '-tags', 'integration', '-count=1', '-p', '1', ...packages], {
  cwd: backend,
  env,
  stdio: ['ignore', 'pipe', 'inherit'],
});
const collector = createCollector();
for await (const line of createInterface({ input: test.stdout })) {
  let event;
  try {
    event = JSON.parse(line);
  } catch {
    console.log(line);
    continue;
  }
  if (event.Action === 'build-output') process.stdout.write(event.Output);
  if (!event.Test && ['pass', 'fail'].includes(event.Action)) {
    console.log(`${event.Action === 'pass' ? 'ok  ' : 'FAIL'} ${event.Package} ${event.Elapsed ?? 0}s`);
  }
  collector.add(event);
}
const status = await new Promise((resolve) => {
  if (test.exitCode !== null) resolve(test.exitCode);
  else test.on('close', resolve);
});

const { counts, failures, skips } = collector;
for (const { name, text } of failures) console.log(`\n--- FAIL ${name}\n${text.slice(-6000)}`);
const withoutDatabase = skips.filter(({ reason }) => isMissingDatabaseSkip(reason));
for (const { name, reason } of skips) {
  console.log(`\nSKIP ${name}\n  ${withoutDatabase.some((skip) => skip.name === name) ? 'NO DATABASE: ' : ''}${reason}`);
}
console.log(`\n${counts.pass} passed, ${counts.fail} failed, ${counts.skip} skipped`);
if (withoutDatabase.length > 0) {
  console.error(`${withoutDatabase.length} tests skipped because they found no database.`);
}
process.exit(status === 0 && counts.fail === 0 && counts.pass > 0 && withoutDatabase.length === 0 ? 0 : 1);
