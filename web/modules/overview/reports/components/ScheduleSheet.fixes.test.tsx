// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { newDraft, type SchedulesPageData } from '../lib/schedules';
import { ScheduleSheet } from './ScheduleSheet';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp/components/Sheet', () => ({
  Sheet: ({
    tabs,
    footer,
    children,
  }: {
    readonly tabs?: React.ReactNode;
    readonly footer?: React.ReactNode;
    readonly children: React.ReactNode;
  }) => (
    <div role="dialog">
      {tabs}
      {children}
      {footer}
    </div>
  ),
}));

const page: SchedulesPageData = {
  schedules: [],
  reports: [{ id: 'sales', title: 'Sales', days: 'span' }],
  time_zone: 'UTC',
  email_ready: true,
};

afterEach(cleanup);

describe('ScheduleSheet recipient count', () => {
  it('counts parsed email addresses instead of raw line count', () => {
    const draft = newDraft('sched-1', 'sales', page, 'a@example.com, b@example.com\nc@example.com');
    render(
      <ScheduleSheet
        start={draft}
        page={page}
        onClose={vi.fn()}
        onSaved={vi.fn()}
        onKeep={vi.fn()}
      />,
    );
    expect(screen.getByText('3 recipients')).toBeTruthy();
  });
});
