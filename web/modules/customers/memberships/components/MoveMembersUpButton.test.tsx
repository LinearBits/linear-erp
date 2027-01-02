// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const state = vi.hoisted(() => ({
  modules: new Set(['memberships']),
  rules: [] as { key: string; source: string; published: boolean }[],
  seesRules: true,
}));
const push = vi.hoisted(() => vi.fn());
const call = vi.hoisted(() => vi.fn());

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push }),
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: call,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({ data: key ? state.rules : undefined }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpBootstrap: () => ({ data: { enabledModules: state.modules } }),
}));
vi.mock('@erp/components/automationAccess', () => ({
  useAutomationAccess: () => ({ rules: state.seesRules }),
}));

import { MoveMembersUpButton } from './MoveMembersUpButton';

const ownRule = { key: 'memberships.tier_policy', source: 'company', published: true };

afterEach(() => {
  cleanup();
  push.mockClear();
  call.mockReset();
  state.modules = new Set(['memberships']);
  state.rules = [];
  state.seesRules = true;
});

async function run(button: string, answer: unknown) {
  call.mockResolvedValue(answer);
  fireEvent.click(screen.getByRole('button', { name: button }));
  const confirm = screen.getAllByRole('button', { name: button }).at(-1);
  fireEvent.click(confirm as HTMLElement);
  await vi.waitFor(() => expect(push).toHaveBeenCalled());
  return push.mock.calls[0]?.[0] as string;
}

describe('MoveMembersUpButton', () => {
  it('needs loyalty points while the company has no tier rule of its own', async () => {
    const view = render(<MoveMembersUpButton tiersAskPoints />);
    expect(screen.queryByRole('button')).toBeNull();
    state.modules = new Set(['memberships', 'loyalty']);
    view.rerender(<MoveMembersUpButton tiersAskPoints={false} />);
    expect(screen.queryByRole('button')).toBeNull();
    view.rerender(<MoveMembersUpButton tiersAskPoints />);
    expect(await run('Move members up', { checked: 4, moved: [] })).toBe(
      'Checked 4 active members. Nobody has the points for a higher tier.',
    );
  });

  it('follows a live tier rule of the company, up and down, without the Loyalty app', async () => {
    state.rules = [ownRule];
    render(
      <MemoryRouter>
        <MoveMembersUpButton tiersAskPoints={false} />
      </MemoryRouter>,
    );
    expect(await run('Move members', { checked: 9, moved: [{}, {}, { down: true }] })).toBe(
      'Moved 2 members up and 1 member down',
    );
    expect(screen.queryByText(/up or down/)).toBeNull();
  });

  it('says so when everybody is where the rule wants them', async () => {
    state.rules = [ownRule];
    render(
      <MemoryRouter>
        <MoveMembersUpButton tiersAskPoints={false} />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Move members' }));
    expect(screen.getByText(/up or down/)).toBeTruthy();
    fireEvent.click(screen.getAllByRole('button', { name: 'Not now' })[0] as HTMLElement);
    expect(await run('Move members', { checked: 1, moved: [] })).toBe(
      'Checked 1 active member. Everybody is on the tier your rule gives them.',
    );
  });

  it.each([
    ['the built-in example', { ...ownRule, source: 'platform' }],
    ['a draft', { ...ownRule, published: false }],
    ['another rule', { ...ownRule, key: 'loyalty.calculate' }],
  ])('is not shown for %s', (_what, rule) => {
    state.rules = [rule];
    render(<MoveMembersUpButton tiersAskPoints={false} />);
    expect(screen.queryByRole('button')).toBeNull();
  });
});
