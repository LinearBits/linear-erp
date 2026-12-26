// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ProfileBanner } from './ProfileBanner';

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  useToast: () => ({ push: vi.fn() }),
}));

afterEach(cleanup);

const banner = (record: Record<string, unknown>) =>
  render(
    <MemoryRouter>
      <ProfileBanner
        record={{ id: 'e1', hire_date: '2024-01-01', employment_status: 'active', ...record }}
        name="Mona"
        today="2026-06-10"
        canCloseAccess
        canSettle={false}
        onChanged={() => undefined}
      />
    </MemoryRouter>,
  );

describe('a last day on the employee profile', () => {
  it('is questioned once it has passed and nobody ended the employment', () => {
    banner({ termination_date: '2026-01-31T00:00:00Z' });
    expect(screen.getByText(/Their last day has passed, but they can still sign in/)).toBeTruthy();
  });

  it.each([
    ['still ahead', { termination_date: '2026-06-30' }],
    ['today', { termination_date: '2026-06-10' }],
    ['on notice', { termination_date: '2026-06-01', leaving_status: 'resigned' }],
    ['already ended', { termination_date: '2026-01-31', employment_status: 'terminated' }],
    ['not set', {}],
  ])('is left alone when %s', (_name, record) => {
    banner(record);
    expect(screen.queryByText(/Their last day has passed/)).toBeNull();
  });
});
