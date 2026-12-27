// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { PartialForm } from './PartialForm';

const savePartial = vi.fn();

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp-platform/api/platformApi', () => ({
  saveTemplatePartial: (...args: unknown[]) => savePartial(...args) as Promise<unknown>,
}));

beforeEach(() => {
  savePartial.mockReset();
  savePartial.mockResolvedValue({});
});
afterEach(cleanup);

describe('PartialForm', () => {
  it('saves a partial, clears the form and puts the cursor back in its name', async () => {
    render(<PartialForm count={0} />);
    const name = screen.getByRole<HTMLInputElement>('textbox', { name: /Name/ });
    const markup = screen.getByRole<HTMLInputElement>('textbox', { name: /Markup/ });
    fireEvent.change(name, { target: { value: 'bank_details' } });
    fireEvent.change(markup, { target: { value: '<p>Pay to {{company.name}}</p>' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save partial' }));

    await waitFor(() => expect(name.value).toBe(''));
    expect(savePartial).toHaveBeenCalledWith({
      name: 'bank_details',
      content: '<p>Pay to {{company.name}}</p>',
    });
    expect(markup.value).toBe('');
    expect(document.activeElement).toBe(name);
  });

  it('asks before the tab closes over an unsaved partial', () => {
    render(<PartialForm count={0} />);
    const leaving = () => {
      const event = new Event('beforeunload', { cancelable: true });
      window.dispatchEvent(event);
      return event.defaultPrevented;
    };
    expect(leaving()).toBe(false);
    fireEvent.change(screen.getByRole('textbox', { name: /Markup/ }), {
      target: { value: '<p>Bank</p>' },
    });
    expect(leaving()).toBe(true);
  });

  it('keeps a partial typed while the previous one was saving', async () => {
    let finish: (value: unknown) => void = () => undefined;
    savePartial.mockImplementationOnce(() => new Promise((resolve) => (finish = resolve)));
    render(<PartialForm count={0} />);
    const name = screen.getByRole<HTMLInputElement>('textbox', { name: /Name/ });
    const markup = screen.getByRole<HTMLInputElement>('textbox', { name: /Markup/ });
    fireEvent.change(name, { target: { value: 'bank_details' } });
    fireEvent.change(markup, { target: { value: '<p>Bank</p>' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save partial' }));
    fireEvent.change(name, { target: { value: 'footer' } });
    fireEvent.change(markup, { target: { value: '<p>Thanks</p>' } });
    finish({});

    const save = screen.getByRole('button', { name: 'Save partial' });
    await waitFor(() => expect(save.getAttribute('aria-busy')).toBeNull());
    expect(savePartial).toHaveBeenCalledTimes(1);
    expect(name.value).toBe('footer');
    expect(markup.value).toBe('<p>Thanks</p>');
  });
});
