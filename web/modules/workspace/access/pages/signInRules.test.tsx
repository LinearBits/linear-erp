/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  push: vi.fn(),
  resource: {} as { data?: unknown; error?: string | null },
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.push }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: mocks.resource.data,
    error: mocks.resource.error ?? null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
}));

import { getSignInRules, sessionChoices, type SignInRules } from '../lib/signInRules';
import { SignInRulesSection } from './SecuritySignInRules';

const hoursAgo = (n: number) => new Date(Date.now() - n * 3_600_000).toISOString();
const rules = (over: Partial<SignInRules> = {}): SignInRules => ({
  methods: [],
  maxHours: 0,
  longestHours: 720,
  offered: ['password', 'google', 'github'],
  paused: false,
  yourMethod: 'google',
  yourSignedInAt: hoursAgo(10),
  ...over,
});
const answer = {
  applies: true,
  allowed_methods: ['google'],
  max_session_hours: 24,
  session_limit_hours: 720,
  offered_methods: ['password', 'google', 'github'],
  methods_paused: false,
  your_method: 'google',
};

beforeEach(() => {
  mocks.resource = { data: rules() };
  mocks.call.mockResolvedValue(answer);
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const way = (name: RegExp) => screen.getByRole<HTMLInputElement>('checkbox', { name });
const save = () => screen.getByRole<HTMLButtonElement>('button', { name: 'Save sign-in rules' });
const period = () =>
  screen.getByRole<HTMLSelectElement>('combobox', { name: /Ask people to sign in again/ });

describe('Sign-in rules', () => {
  it('accepts every way until some are taken off, and saves what is left', async () => {
    render(<SignInRulesSection canEdit />);
    expect([way(/password/i), way(/Google/), way(/GitHub/)].map((c) => c.checked)).toEqual([
      true,
      true,
      true,
    ]);
    expect(save().disabled).toBe(true);
    fireEvent.click(way(/password/i));
    fireEvent.click(way(/GitHub/));
    fireEvent.change(period(), { target: { value: '24' } });
    await act(async () => {
      fireEvent.click(save());
    });
    expect(mocks.call).toHaveBeenCalledWith('updateWorkspaceSignInRules', {
      allowed_methods: ['google'],
      max_session_hours: 24,
    });
    expect(mocks.push).toHaveBeenCalledWith('Sign-in rules saved', 'success');
  });

  it('sends no list when every way is accepted, so a way added later is too', async () => {
    mocks.resource = { data: rules({ methods: ['google'] }) };
    render(<SignInRulesSection canEdit />);
    fireEvent.click(way(/password/i));
    fireEvent.click(way(/GitHub/));
    await act(async () => {
      fireEvent.click(save());
    });
    expect(mocks.call.mock.calls[0]?.[1]).toEqual({ allowed_methods: [], max_session_hours: 0 });
  });

  it('does not let an owner shut themselves out', () => {
    render(<SignInRulesSection canEdit />);
    fireEvent.click(way(/Google/));
    expect(screen.getByText(/You signed in with Google\. Keep it on the list/)).toBeTruthy();
    expect(save().disabled).toBe(true);
    fireEvent.click(way(/password/i));
    fireEvent.click(way(/GitHub/));
    expect(screen.getByText('Choose at least one way to sign in.')).toBeTruthy();
  });

  it('asks for a new sign-in when it does not know how the owner signed in', () => {
    mocks.resource = { data: rules({ yourMethod: '', yourSignedInAt: '' }) };
    render(<SignInRulesSection canEdit />);
    fireEvent.click(way(/GitHub/));
    expect(screen.getByText(/Sign in to LinearBits again before you choose/)).toBeTruthy();
    expect(save().disabled).toBe(true);
  });

  it('says when the new limit ends the owner’s own sign-in', () => {
    render(<SignInRulesSection canEdit />);
    fireEvent.change(period(), { target: { value: '12' } });
    expect(screen.queryByText(/Your own sign-in is older/)).toBeNull();
    fireEvent.change(period(), { target: { value: '8' } });
    expect(screen.getByText(/Your own sign-in is older than 8 hours/)).toBeTruthy();
    expect(save().disabled).toBe(false);
  });

  it('greys out what LinearBits cannot do, with the reason', () => {
    render(<SignInRulesSection canEdit />);
    for (const name of ['Require two-step sign-in', 'Require company sign-in']) {
      const control = screen.getByRole<HTMLButtonElement>('switch', { name });
      expect(control.getAttribute('aria-checked')).toBe('false');
      expect(control.disabled || control.getAttribute('aria-disabled') === 'true').toBe(true);
    }
    expect(screen.getByText(/a LinearBits account has no second step yet/)).toBeTruthy();
  });

  it('is read only for anybody but an owner, and says when a rule is waiting', () => {
    mocks.resource = { data: rules({ methods: ['phone'], paused: true }) };
    render(<SignInRulesSection canEdit={false} />);
    expect(screen.queryByRole('button', { name: 'Save sign-in rules' })).toBeNull();
    expect(period().disabled).toBe(true);
    expect(screen.getByText(/no longer offers any of the ways/)).toBeTruthy();
    expect(screen.getByText('Off')).toBeTruthy();
  });

  it('offers a retry when the rules did not load, and never guesses them', async () => {
    mocks.resource = { error: 'Network down' };
    render(<SignInRulesSection canEdit />);
    expect(screen.getByText('The sign-in rules could not load')).toBeTruthy();
    mocks.call.mockResolvedValue({ applies: false });
    await expect(getSignInRules(new AbortController().signal)).rejects.toThrow(/did not say/);
  });

  it('keeps a limit of the workspace’s own among the choices', () => {
    expect(sessionChoices(rules({ maxHours: 36 })).map((c) => c.label)).toEqual([
      'As long as LinearBits keeps it (30 days)',
      'Every 8 hours',
      'Every 12 hours',
      'Every day',
      'Every 36 hours',
      'Every 3 days',
      'Every 7 days',
    ]);
  });
});
