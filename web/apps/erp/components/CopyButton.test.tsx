/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CopyButton } from './CopyButton';

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('CopyButton', () => {
  it('copies text to clipboard and announces copied status outside the button', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });

    render(<CopyButton value="cus_12345" label="Copy customer ID" />);
    const btn = screen.getByRole('button', { name: 'Copy customer ID' });
    fireEvent.click(btn);

    await waitFor(() => expect(writeText).toHaveBeenCalledWith('cus_12345'));
    expect(btn.hasAttribute('data-copied')).toBe(true);
    expect(screen.getByRole('status').textContent?.trim()).toBe('Copied');
  });
});
