/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ScrollFade } from './ScrollFade';

afterEach(cleanup);

describe('ScrollFade', () => {
  it('reveals an RTL status beyond the left edge and ignores explicitly non-current items', async () => {
    const filters = (active: boolean) => (
      <ScrollFade aria-label="Order status" style={{ direction: 'rtl' }}>
        <button tabIndex={0} type="button" aria-current="false">
          All
        </button>
        <button tabIndex={0} type="button" aria-current={active ? 'page' : 'false'}>
          Invoiced
        </button>
      </ScrollFade>
    );
    const view = render(filters(false));
    const strip = screen.getByLabelText('Order status');
    const invoiced = screen.getByRole('button', { name: 'Invoiced' });
    Object.defineProperties(strip, {
      scrollWidth: { value: 760 },
      clientWidth: { value: 320 },
      scrollLeft: { value: -130, writable: true },
    });
    strip.getBoundingClientRect = () => new DOMRect(16, 0, 320, 44);
    invoiced.getBoundingClientRect = () => new DOMRect(-100, 0, 90, 44);
    strip.scrollTo = vi.fn();
    invoiced.focus();
    view.rerender(filters(true));
    await waitFor(() =>
      expect(strip.scrollTo).toHaveBeenCalledWith(expect.objectContaining({ left: -270 })),
    );
    expect(document.activeElement).toBe(invoiced);
    expect(strip.hasAttribute('data-scroll-start')).toBe(true);
    expect(strip.hasAttribute('data-scroll-end')).toBe(true);
    strip.scrollLeft = -440;
    fireEvent.scroll(strip);
    expect(strip.hasAttribute('data-scroll-start')).toBe(true);
    expect(strip.hasAttribute('data-scroll-end')).toBe(false);
    strip.scrollLeft = 0;
    fireEvent.scroll(strip);
    expect(strip.hasAttribute('data-scroll-start')).toBe(false);
    expect(strip.hasAttribute('data-scroll-end')).toBe(true);
  });

  it('renders an overflow scroll container with the erp-scroll-fade slot', () => {
    render(
      <ScrollFade aria-label="Status filters">
        <button tabIndex={0} type="button" aria-pressed="true">
          All
        </button>
        <button tabIndex={0} type="button">
          Active
        </button>
      </ScrollFade>,
    );
    const el = screen.getByLabelText('Status filters');
    expect(el.getAttribute('data-slot')).toBe('scroll-fade');
    expect(el.className).toContain('erp-scroll-fade');
  });
});
