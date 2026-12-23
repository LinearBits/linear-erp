// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import { ScheduleReportLink } from './ScheduleReportLink';

const state = vi.hoisted(() => ({
  can: (_: string) => true,
  modules: undefined as ReadonlySet<string> | undefined,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => state.can,
  useErpBootstrap: () => ({ data: { enabledModules: state.modules } }),
}));

const show = () =>
  render(
    <MemoryRouter>
      <ScheduleReportLink report="profit_loss" />
    </MemoryRouter>,
  );

afterEach(() => {
  cleanup();
  state.can = () => true;
  state.modules = undefined;
});

it('opens a new schedule of the report', () => {
  show();
  expect(screen.getByRole('link', { name: 'Email it' }).getAttribute('href')).toBe(
    '/erp/reports/schedules?new=profit_loss',
  );
});

it('is not there for somebody who may not export, or without the reports app', () => {
  state.can = (permission) => permission !== 'reports:export';
  show();
  expect(screen.queryByRole('link')).toBeNull();
  cleanup();
  state.can = () => true;
  state.modules = new Set(['accounting']);
  show();
  expect(screen.queryByRole('link')).toBeNull();
});
