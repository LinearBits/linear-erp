// @vitest-environment happy-dom
import { cleanup, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { openWorkspace, ORDER_GUIDE, show, stored } from './ruleServer.testkit';
import { parseRuleGuide } from '../lib/ruleFields';
import type { WorkflowRevision } from '../lib/workflowApi';
import { LogicRevisionDiffSheet } from './LogicRevisionDiffSheet';

const words = parseRuleGuide(ORDER_GUIDE);
const version = (number: string, rows: readonly (readonly string[])[]): WorkflowRevision => ({
  id: `r${number}`,
  version: number,
  status: 'published',
  summary: `Limit ${number}`,
  createdAt: '2026-12-18T10:00:00Z',
  content: {
    tables: [stored('t1', 'Large orders', ['total'], ['allowed', 'message'], rows)],
  },
});
const compare = (revision: WorkflowRevision, earlier?: WorkflowRevision) =>
  show(
    '/',
    <LogicRevisionDiffSheet
      revision={revision}
      earlier={earlier}
      words={words}
      onClose={vi.fn()}
    />,
  );
const sheet = () => screen.getByRole('dialog', { name: 'What version 2 changed' });

beforeEach(openWorkspace);
afterEach(cleanup);

it('says what a version changed in the words of the rule, and shows the code only below', async () => {
  await compare(
    version('2', [['> 2000', 'false', '"Ask the manager"']]),
    version('1', [['> 1000', 'false', '"Ask the manager"']]),
  );
  expect(sheet().textContent).toContain('Against version 1, the one before it');
  expect(sheet().textContent).toContain('“Limit 2”');
  const changes = within(sheet()).getByRole('list', { name: 'What changes' });
  expect(changes.textContent).toContain('Total is more than 1,000');
  expect(changes.textContent).toContain('Total is more than 2,000');
  expect(changes.textContent).not.toContain('nodes');
  expect(within(sheet()).getByText('For developers: as it is stored')).toBeTruthy();
});

it('says when a version changed nothing', async () => {
  const rows = [['> 1000', 'false', '"Ask the manager"']];
  await compare(version('2', rows), version('1', rows));
  expect(sheet().textContent).toContain('It says the same as the version before it.');
});

it('shows the first version as new', async () => {
  await compare(version('2', [['> 1000', 'false', '"Ask the manager"']]));
  expect(sheet().textContent).toContain('It is the first version');
  expect(within(sheet()).getByRole('list', { name: 'What changes' }).textContent).toContain('New');
});
