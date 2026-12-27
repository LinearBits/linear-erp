/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  secretProblem,
  togglePreset,
  WEBHOOK_EVENT_GROUPS,
  WEBHOOK_PRESETS,
} from '../lib/webhookEvents';
import { NewWebhookForm } from './NewWebhookForm';

const mocks = vi.hoisted(() => ({ call: vi.fn() }));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
}));

const preset = (id: string) => WEBHOOK_PRESETS.find((p) => p.id === id)!;

beforeEach(() => {
  mocks.call.mockReset().mockResolvedValue({});
});
afterEach(cleanup);

function openForm() {
  const onCreated = vi.fn();
  const onDirtyChange = vi.fn();
  const { container } = render(
    <NewWebhookForm
      formId="f"
      onBusy={vi.fn()}
      onCreated={onCreated}
      onDirtyChange={onDirtyChange}
    />,
  );
  return {
    onCreated,
    onDirtyChange,
    address: screen.getByLabelText<HTMLInputElement>(/^Address/),
    secret: screen.getByLabelText<HTMLInputElement>(/^Signing secret/),
    submit: () => fireEvent.submit(container.querySelector('form')!),
  };
}

const press = (name: RegExp) => fireEvent.click(screen.getByRole('button', { name }));
const checked = () =>
  screen
    .getAllByRole<HTMLInputElement>('checkbox')
    .filter((box) => box.checked)
    .map((box) => box.closest('label')?.textContent);

describe('webhook presets', () => {
  it('name only events the form offers, at a reserved example address', () => {
    const offered = WEBHOOK_EVENT_GROUPS.flatMap((g) => g.events.map((e) => e.value));
    for (const item of WEBHOOK_PRESETS) {
      expect(item.events.length).toBeGreaterThan(0);
      for (const event of item.events) expect(offered).toContain(event);
      expect(new URL(item.address)).toMatchObject({ protocol: 'https:' });
      expect(new URL(item.address).hostname).toMatch(/\.example\.com$/);
    }
  });

  it('keep a selection made by hand', () => {
    const own = ['user.created'];
    const both = togglePreset(own, preset('stock'), false);
    expect(both).toEqual(['user.created', 'stock.low']);
    expect(togglePreset(both, preset('stock'), false)).toEqual(own);
  });

  it('replace only what the form opened with', () => {
    expect(togglePreset(['sale.created'], preset('stock'), true)).toEqual(['stock.low']);
  });

  it('share no event, so turning one off never breaks another', () => {
    const events = WEBHOOK_PRESETS.flatMap((item) => item.events);
    expect(new Set(events).size).toBe(events.length);
  });
});

describe('NewWebhookForm', () => {
  it('swaps the example address and the untouched default for a preset', () => {
    const form = openForm();
    expect(checked()).toEqual(['Sale made']);
    press(/^Low stock/);
    expect(checked()).toEqual(['Stock low']);
    expect(form.address.placeholder).toBe(preset('stock').address);
    expect(form.address.value).toBe('');
    expect(screen.getByRole('status').textContent).toContain('1 event chosen');
    expect(form.onDirtyChange).toHaveBeenLastCalledWith(true);

    press(/^Customers/);
    expect(checked()).toEqual(['Customer added', 'Customer changed', 'Stock low']);
    expect(screen.getByRole('button', { name: /^Low stock/ }).getAttribute('aria-pressed')).toBe(
      'true',
    );
  });

  it('asks for the secret the server requires before sending', async () => {
    const form = openForm();
    fireEvent.change(form.address, { target: { value: 'https://hooks.example.com/a' } });
    form.submit();
    expect(screen.getByText(/Enter a signing secret/)).toBeTruthy();
    fireEvent.change(form.secret, { target: { value: 'too short' } });
    form.submit();
    expect(screen.getByText('Use at least 16 characters.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();

    const typed = 'x'.repeat(16);
    fireEvent.change(form.secret, { target: { value: typed } });
    form.submit();
    await waitFor(() => expect(form.onCreated).toHaveBeenCalled());
    expect(mocks.call).toHaveBeenCalledWith('registerWebhook', {
      url: 'https://hooks.example.com/a',
      events: ['sale.created'],
      secret: typed,
    });
  });

  it('measures a secret as the server does', () => {
    expect(secretProblem('é'.repeat(8))).toBeNull();
    expect(secretProblem('x'.repeat(151))).toMatch(/150/);
  });

  it('sends an entered webhook name when registering', async () => {
    const form = openForm();
    const nameInput = screen.getByLabelText<HTMLInputElement>(/^Name/);
    fireEvent.change(nameInput, { target: { value: '  ERP sync  ' } });
    fireEvent.change(form.address, { target: { value: 'https://hooks.example.com/named' } });
    const secret = 'y'.repeat(16);
    fireEvent.change(form.secret, { target: { value: secret } });
    form.submit();
    await waitFor(() => expect(form.onCreated).toHaveBeenCalled());
    expect(mocks.call).toHaveBeenCalledWith('registerWebhook', {
      name: 'ERP sync',
      url: 'https://hooks.example.com/named',
      events: ['sale.created'],
      secret,
    });
  });
});
