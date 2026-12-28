/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { BatchCodesSheet } from './BatchCodesSheet';

const { createEntity, push } = vi.hoisted(() => ({
  createEntity: vi.fn(async (_entity: string, _record: Record<string, unknown>) => ({})),
  push: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({ createEntity }));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push }),
}));

afterEach(() => {
  cleanup();
  createEntity.mockReset();
  createEntity.mockImplementation(async () => ({}));
  push.mockClear();
});

function renderSheet(onClose = vi.fn()) {
  render(<BatchCodesSheet open onClose={onClose} taken={new Set()} />);
  return onClose;
}

describe('BatchCodesSheet', () => {
  it('puts a refused batch on the field to fix and focuses it', async () => {
    renderSheet();
    const count = screen.getByRole('textbox', { name: 'How many' });
    fireEvent.change(count, { target: { value: '500' } });
    fireEvent.click(screen.getByRole('button', { name: 'Make codes' }));
    await waitFor(() => expect(document.activeElement).toBe(count));
    expect(count.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByRole('alert').textContent).toBe('Make between 1 and 100 codes at a time.');
    expect(createEntity).not.toHaveBeenCalled();
  });

  it('asks before dropping typed settings, and closes at once when there are none', () => {
    const onClose = renderSheet();
    fireEvent.click(screen.getByRole('button', { name: 'Close panel' }));
    expect(onClose).toHaveBeenCalledOnce();

    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), { target: { value: 'Flyer' } });
    fireEvent.click(screen.getByRole('button', { name: 'Close panel' }));
    expect(onClose).toHaveBeenCalledOnce();
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(2);
    expect(screen.getByRole<HTMLInputElement>('textbox', { name: 'Name' }).value).toBe('');
  });

  it('moves focus to the new codes once they are made', async () => {
    renderSheet();
    fireEvent.change(screen.getByRole('textbox', { name: 'How many' }), { target: { value: '2' } });
    fireEvent.click(screen.getByRole('button', { name: 'Make codes' }));
    const result = await screen.findByText('2 codes are ready.');
    await waitFor(() => expect(document.activeElement).toBe(result));
    expect(result.hasAttribute('data-erp-landing')).toBe(true);
    expect(createEntity).toHaveBeenCalledTimes(2);
  });

  it('retries a taken code but stops at any other refusal and says why', async () => {
    createEntity
      .mockRejectedValueOnce(new ErpApiError('code taken', 409))
      .mockResolvedValueOnce({})
      .mockRejectedValueOnce(new ErpApiError('You may not create coupons', 403));
    renderSheet();
    fireEvent.change(screen.getByRole('textbox', { name: 'How many' }), { target: { value: '5' } });
    fireEvent.click(screen.getByRole('button', { name: 'Make codes' }));
    await waitFor(() =>
      expect(push).toHaveBeenCalledWith(
        '1 code made; stopped: You may not create coupons',
        'error',
      ),
    );
    expect(createEntity).toHaveBeenCalledTimes(3);
  });
});
