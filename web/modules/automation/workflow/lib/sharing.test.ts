import { describe, expect, it } from 'vitest';
import {
  isInstalled,
  mayInstallTemplates,
  parseInstalled,
  platformTemplateId,
} from './marketplace';
import { buildRunSteps } from './runTimeline';
import { parseRun } from './runs';
import { linkExpiry, parseSharedWorkflow, parseShareSettings, shareUrl } from './sharing';
import { parseTemplate } from './templates';
import { runWaterfall } from './waterfall';

describe('workflow sharing', () => {
  it('reads the sharing state, falling back to the company', () => {
    const settings = parseShareSettings({
      visibility: 'PUBLIC',
      members: [
        { userId: 'u1', email: 'amira@shop.test', role: 'Editor', addedAt: '2026-11-01T00:00:00Z' },
        { email: 'nobody@shop.test' },
      ],
      linkEnabled: true,
      shareLink: 'tok-1',
      linkExpiresAt: '2026-12-01T00:00:00Z',
    });
    expect(settings).toMatchObject({
      visibility: 'public',
      linkEnabled: true,
      token: 'tok-1',
      linkExpiresAt: '2026-12-01T00:00:00Z',
    });
    expect(settings.members).toEqual([
      {
        userId: 'u1',
        name: 'amira@shop.test',
        email: 'amira@shop.test',
        role: 'editor',
        addedAt: '2026-11-01T00:00:00Z',
      },
    ]);
    expect(parseShareSettings({ visibility: 'galaxy' }).visibility).toBe('team');
    expect(parseShareSettings(null)).toMatchObject({ members: [], linkEnabled: false, token: '' });
  });

  it('builds the link and its deadline', () => {
    expect(shareUrl('a b', 'https://linearbits.test')).toBe(
      'https://linearbits.test/erp/workflow/shared/a%20b',
    );
    const now = new Date('2026-11-28T00:00:00Z');
    expect(linkExpiry('7d', now)).toBe('2026-12-05T00:00:00.000Z');
    expect(linkExpiry('never', now)).toBeUndefined();
  });

  it('reads a shared workflow in order from its trigger, without notes', () => {
    const view = parseSharedWorkflow({
      name: 'Chase invoices',
      nodes: [
        {
          id: 'mail',
          type: 'unknown-sender',
          data: { label: 'Send reminder' },
          position: { x: 0, y: 0 },
        },
        {
          id: 'start',
          type: 'receive-scheduled-trigger',
          name: 'Start',
          position: { x: 0, y: 0 },
          inputs: [{ name: 'scheduleExpression', value: 'manual-execution', type: 'string' }],
        },
        { id: 'loose', type: 'unknown-step', name: 'Loose end', position: { x: 0, y: 0 } },
        { id: 'bad' },
      ],
      edges: [
        { source: 'start', target: 'mail' },
        { source: 'mail', target: 'ghost' },
      ],
    });
    expect(view.steps[0]!.kind).toBe('trigger');
    expect(view.name).toBe('Chase invoices');
    expect(view.steps.map((s) => s.id)).toEqual(['start', 'mail', 'loose']);
    expect(view.steps[0]!.next).toEqual(['Send reminder']);
    expect(view.steps[1]).toMatchObject({ title: 'Send reminder', next: [] });
    expect(view.steps[2]!.next).toEqual([]);
    const untriggered = parseSharedWorkflow({
      nodes: [
        { id: 'x', type: 'unknown-a', name: 'X', position: { x: 0, y: 0 } },
        { id: 'y', type: 'unknown-b', name: 'Y', position: { x: 0, y: 0 } },
      ],
      edges: [{ source: 'y', target: 'x' }],
    });
    expect(untriggered.steps.map((s) => s.id)).toEqual(['y', 'x']);
    expect(parseSharedWorkflow(null)).toEqual({
      name: 'Shared workflow',
      description: '',
      steps: [],
    });
  });
});

describe('template marketplace', () => {
  const library = parseTemplate({ id: 'platform-wf:p1', name: 'Low stock alert' })!;
  const own = parseTemplate({ id: 'mine', name: 'Ours' })!;

  it('installs only LinearBits library templates, and knows the installed ones', () => {
    expect(platformTemplateId(library)).toBe('p1');
    expect(platformTemplateId(own)).toBe('');
    const installed = parseInstalled({
      data: [{ sourcePlatformTemplateId: 'p1' }, { sourcePlatformTemplateId: '' }, {}],
    });
    expect([...installed]).toEqual(['p1']);
    expect(isInstalled(library, installed)).toBe(true);
    expect(isInstalled(own, installed)).toBe(false);
    expect(parseInstalled([{ sourcePlatformTemplateId: 'p2' }]).has('p2')).toBe(true);
  });

  it('offers installing to workspace admins', () => {
    expect(mayInstallTemplates('tenant_admin')).toBe(true);
    expect(mayInstallTemplates('Owner')).toBe(true);
    expect(mayInstallTemplates('cashier')).toBe(false);
    expect(mayInstallTemplates(undefined)).toBe(false);
  });
});

describe('run waterfall', () => {
  const run = parseRun({
    id: 'r1',
    status: 'completed',
    startedAt: '2026-11-01T10:00:00Z',
    endedAt: '2026-11-01T10:00:10Z',
    nodeExecutions: [
      {
        nodeId: 'a',
        status: 'completed',
        startedAt: '2026-11-01T10:00:00Z',
        endedAt: '2026-11-01T10:00:01Z',
      },
      {
        nodeId: 'b',
        status: 'completed',
        startedAt: '2026-11-01T10:00:02Z',
        endedAt: '2026-11-01T10:00:10Z',
      },
      { nodeId: 'c', status: 'pending' },
    ],
    workflowDefinition: { nodes: [] },
  })!;

  it('places each timed step on the run axis and marks the slowest', () => {
    const waterfall = runWaterfall(run, buildRunSteps(run), Date.parse('2026-11-01T10:01:00Z'));
    expect(waterfall.totalMs).toBe(10_000);
    expect(waterfall.bars.map((b) => [b.key, b.offset, b.width])).toEqual([
      ['a', 0, 0.1],
      ['b', 0.2, 0.8],
    ]);
    expect(waterfall.slowest).toBe('b');
  });

  it('is empty when no step reported a start', () => {
    const bare = parseRun({ id: 'r2', status: 'executing', workflowDefinition: { nodes: [] } })!;
    expect(runWaterfall(bare, buildRunSteps(bare), 0)).toEqual({
      totalMs: 0,
      bars: [],
      slowest: '',
    });
  });
});
