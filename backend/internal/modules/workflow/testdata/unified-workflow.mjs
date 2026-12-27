import assert from 'node:assert/strict';
import { realpathSync } from 'node:fs';
import { createRequire } from 'node:module';
import { resolve } from 'node:path';
import { text } from 'node:stream/consumers';
import { pathToFileURL } from 'node:url';

const host = process.argv[3];
const { resolveSiblingSuite } = await import(pathToFileURL(resolve(host, 'scripts/lib/siblingSuites.mjs')));
const workflow = resolve(resolveSiblingSuite(host, 'erp').modulesDir, 'automation/workflow');
assert.equal(realpathSync(workflow), realpathSync('web/modules/automation/workflow'));
const require = createRequire(resolve(host, 'package.json'));
const { createServer } = await import(pathToFileURL(require.resolve('vite')));
const payload = JSON.parse(await text(process.stdin));
const server = await createServer({
  root: host,
  configFile: resolve(host, 'vitest.erp.config.ts'),
  mode: 'test',
  logLevel: 'silent',
  server: { middlewareMode: true, watch: null, hmr: false },
  optimizeDeps: { noDiscovery: true },
  resolve: { dedupe: ['react', 'react-dom', 'lucide-react'] },
});
const load = (file) => server.ssrLoadModule(resolve(workflow, file));

async function scenarios() {
  const { scenarioInput } = await load('decision-table/ScenarioTest.tsx');
  assert.ok(Object.keys(payload).length);
  for (const [key, cases] of Object.entries(payload)) {
    assert.ok(cases.length, key);
    for (const { id, input } of cases) {
      assert.deepEqual(scenarioInput(JSON.stringify(input)), input, key + '/' + id);
    }
  }
  for (const invalid of ['null', '[]', '{']) assert.equal(scenarioInput(invalid), null);
}

async function catalog() {
  const { readLogicCatalog } = await load('lib/logicCatalog.ts');
  const { isChosenInput } = await load('lib/ruleFields.ts');
  const rules = readLogicCatalog(payload);
  assert.ok(rules.length);
  assert.equal(rules.length, payload.entries.length);
  for (const [index, rule] of rules.entries()) {
    const entry = payload.entries[index];
    for (const field of ['key', 'title', 'description', 'module']) {
      assert.equal(rule[field], entry[field], entry.key + '/' + field);
    }
    assert.deepEqual(rule.inputs, Object.keys(entry.inputSchema?.properties ?? {}), entry.key);
    assert.deepEqual(rule.outputs, Object.keys(entry.outputSchema?.properties ?? {}), entry.key);
    for (const field of entry.inputSchema?.required ?? []) {
      if (!isChosenInput(field)) {
        assert.ok(Object.hasOwn(rule.sample, field), entry.key + '/' + field);
      }
    }
  }
}

async function triggers() {
  const { TRIGGER_EVENTS, RECORD_TYPE_EVENTS, MANUAL_EVENT, WEBHOOK_EVENT, isScheduleEvent } =
    await load('lib/stepKinds.ts');
  const { encode, decodeCandidates } = await load('lib/stepCodec.ts');
  let named = 0;
  for (const { value: event } of TRIGGER_EVENTS) {
    if (event === MANUAL_EVENT || event === WEBHOOK_EVENT || isScheduleEvent(event)) continue;
    const generic = RECORD_TYPE_EVENTS.has(event);
    const encoded = encode({ type: 'trigger', data: { event, entityType: 'Customer' } });
    assert.equal(encoded.type, 'receive-erp-event', event);
    const inputs = Object.fromEntries(encoded.inputs.map(({ name, value }) => [name, value]));
    const { state } = decodeCandidates(encoded.type, inputs, {});
    assert.equal(state.event, event);
    assert.equal(state.entityType, generic ? 'Customer' : undefined, event);
    if (!generic) {
      const entity = payload.samples[event]?.[0]?.trigger.payload.entity_type;
      assert.ok(entity, event);
      assert.equal(payload.entities[event], entity, event);
      named++;
    }
  }
  assert.ok(named);
}

try {
  await ({ scenarios, catalog, triggers })[process.argv[2]]();
} finally {
  await server.close();
}
