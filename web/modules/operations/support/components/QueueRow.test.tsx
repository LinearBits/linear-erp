// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';
import { resolutionClock } from '../lib/sla';
import { SUPPORT_KINDS } from '../lib/supportBoard';
import { QueueRow } from './QueueRow';

afterEach(cleanup);

const NOW = Date.parse('2026-12-02T12:00:00Z');
const kind = SUPPORT_KINDS[0]!;

function renderRow(record: ErpRecord) {
  return render(
    <MemoryRouter>
      <ol>
        <QueueRow
          item={{ record, clock: resolutionClock(record, NOW) }}
          kind={kind}
          refs={new Map([['u1', 'Ana Ruiz']])}
        />
      </ol>
    </MemoryRouter>,
  );
}

describe('QueueRow', () => {
  it('names who the row is assigned to, with no bare arrow in the text', () => {
    renderRow({
      id: 't1',
      subject: 'Till offline',
      status: 'open',
      assigned_to_id: 'u1',
      opened_at: '2026-12-02T10:00:00Z',
    });
    const row = screen.getByRole('link');
    expect(row.textContent).toContain('Assigned to Ana Ruiz');
    expect(row.textContent).not.toContain('→');
  });

  it('flags a row nobody is on', () => {
    renderRow({ id: 't2', subject: 'Refund', status: 'open', opened_at: '2026-12-02T10:00:00Z' });
    expect(screen.getByText('Nobody on it').className).toContain('text-warn');
  });
});
