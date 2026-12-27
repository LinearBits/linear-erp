import { describe, expect, it, vi } from 'vitest';
import { createTemplateRun, type CreateRecord, type RunStep } from './templateRun';

const leaf = (id: string): RunStep => ({ id, label: id, entity: 'Task', record: { title: id } });
const parent = (id: string) => ({ parent_task_id: id });
const plan = (): RunStep => ({
  id: 'project',
  label: 'Launch',
  entity: 'Project',
  record: { name: 'Launch' },
  link: (id) => ({ linked_entity_id: id }),
  children: [
    { ...leaf('a'), link: parent, children: [leaf('a1'), leaf('a2')] },
    leaf('b'),
    leaf('c'),
  ],
});

/** A server that keeps what it saved by idempotency key, and fails when told to. */
function server() {
  const saved = new Map<string, Record<string, unknown>>();
  const calls: { readonly title: string; readonly key: string }[] = [];
  const failures = new Map<string, 'refuse' | 'drop'>();
  const create: CreateRecord = async (_entity, record, key = '') => {
    const title = String(record['title'] ?? record['name']);
    calls.push({ title, key });
    const failure = failures.get(title);
    failures.delete(title);
    if (failure === 'refuse') {
      throw Object.assign(new Error('The title is taken.'), { status: 422 });
    }
    const row = saved.get(key) ?? { ...record, id: `id-${title}` };
    saved.set(key, row);
    if (failure === 'drop') throw new TypeError('Failed to fetch');
    return row;
  };
  return { create, saved, calls, failures };
}

describe('createTemplateRun', () => {
  it('creates a parent first and ties the children to it', async () => {
    const api = server();
    const run = createTemplateRun([plan()], api.create);
    const seen: number[] = [];
    run.subscribe(() => seen.push(run.getState().done));
    const state = await run.start();

    expect(state).toMatchObject({ finished: true, running: false, done: 6, failed: [] });
    expect(api.calls[0]?.title).toBe('Launch');
    const rows = [...api.saved.values()];
    expect(rows.find((row) => row['title'] === 'b')).toMatchObject({
      linked_entity_id: 'id-Launch',
    });
    expect(rows.find((row) => row['title'] === 'a1')).toMatchObject({ parent_task_id: 'id-a' });
    expect(seen).toEqual([...seen].sort((x, y) => x - y));
  });

  it('carries on after a failure and later saves only what is missing', async () => {
    const api = server();
    api.failures.set('a', 'refuse');
    const run = createTemplateRun([plan()], api.create);
    const first = await run.start();

    expect(first.finished).toBe(false);
    expect(first.done).toBe(3);
    expect(first.failed.map((item) => [item.step.id, item.error])).toEqual([
      ['a', 'The title is taken.'],
    ]);
    expect(first.steps.filter((item) => item.status === 'waiting').map((s) => s.step.id)).toEqual([
      'a1',
      'a2',
    ]);

    const before = api.calls.length;
    const second = await run.start();
    expect(second.finished).toBe(true);
    expect(api.calls.slice(before).map((call) => call.title)).toEqual(['a', 'a1', 'a2']);
    expect(api.saved.size).toBe(6);
  });

  it('sends the same key again when the answer was lost, so nothing is doubled', async () => {
    const api = server();
    api.failures.set('b', 'drop');
    const run = createTemplateRun([plan()], api.create);
    expect((await run.start()).failed).toHaveLength(1);
    expect((await run.start()).finished).toBe(true);

    const keys = api.calls.filter((call) => call.title === 'b').map((call) => call.key);
    expect(keys).toHaveLength(2);
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
    expect(api.saved.size).toBe(6);
  });

  it('makes nothing under a project that was not saved', async () => {
    const api = server();
    api.failures.set('Launch', 'refuse');
    const state = await createTemplateRun([plan()], api.create).start();
    expect(state).toMatchObject({ done: 0, finished: false });
    expect(api.calls).toHaveLength(1);
  });

  it('runs once when started twice, and does nothing when finished', async () => {
    const create = vi.fn(server().create);
    const run = createTemplateRun([plan()], create);
    await Promise.all([run.start(), run.start()]);
    await run.start();
    expect(create).toHaveBeenCalledTimes(6);
  });
});
