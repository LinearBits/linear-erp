// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { UuidGuide } from './UuidGuide';

const QUESTION = 'What is the difference between a UUID and a GUID?';

describe('UuidGuide', () => {
  const scrollIntoView = vi.fn();
  const original = Element.prototype.scrollIntoView;
  beforeEach(() => {
    Element.prototype.scrollIntoView = scrollIntoView;
  });
  afterEach(() => {
    cleanup();
    Element.prototype.scrollIntoView = original;
    scrollIntoView.mockReset();
  });

  it('unfolds a folded section when the contents list jumps to it', async () => {
    render(<UuidGuide />);
    const section = document.getElementById('uuid-guide-collisions');
    expect(section).not.toBeNull();
    const toggle = within(section as HTMLElement).getByRole('button', { name: /Collision odds/ });
    fireEvent.click(toggle);
    expect(toggle.getAttribute('aria-expanded')).toBe('false');

    const focus = vi.spyOn(toggle, 'focus');
    const contents = screen.getByRole('navigation', { name: 'Guide sections' });
    fireEvent.click(within(contents).getByRole('button', { name: /Collision odds/ }));
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(document.activeElement).toBe(toggle);
    expect(focus).toHaveBeenCalledWith({ preventScroll: true });
    await waitFor(() => expect(scrollIntoView).toHaveBeenCalledTimes(1));
  });

  it('keeps the On this page index off paper', () => {
    render(<UuidGuide />);
    const index = screen.getByRole('complementary', { name: 'On this page' });
    expect(index.getAttribute('data-print')).toBe('hide');
  });

  it('filters UUID versions and exposes copy controls for the format examples', () => {
    render(<UuidGuide />);
    fireEvent.change(screen.getByLabelText('Filter UUID versions'), {
      target: { value: 'sortable' },
    });
    const versions = within(document.getElementById('uuid-guide-versions') as HTMLElement);
    expect(versions.getAllByRole('rowheader').map((row) => row.textContent)).toEqual(['v7', 'v6']);
    expect(screen.getByRole('button', { name: 'Copy Canonical example' })).toBeTruthy();
  });

  it('preserves collapsed answers when filtering questions', () => {
    render(<UuidGuide />);
    fireEvent.click(screen.getByRole('button', { name: QUESTION }));
    const search = screen.getByLabelText('Search questions');
    fireEvent.change(search, { target: { value: 'no-matching-question' } });
    expect(screen.queryByRole('button', { name: QUESTION })).toBeNull();
    fireEvent.change(search, { target: { value: 'guid' } });
    expect(screen.getByRole('button', { name: QUESTION }).getAttribute('aria-expanded')).toBe(
      'false',
    );
  });

  it('keeps each FAQ question a heading whose button shows or hides its answer', () => {
    render(<UuidGuide />);
    const heading = screen.getByRole('heading', { level: 3, name: QUESTION });
    const button = within(heading).getByRole('button');
    const answer = document.getElementById(button.getAttribute('aria-controls') ?? '');
    expect(button.getAttribute('aria-expanded')).toBe('true');
    expect(answer?.hidden).toBe(false);

    fireEvent.click(button);
    expect(button.getAttribute('aria-expanded')).toBe('false');
    expect(answer?.hidden).toBe(true);

    fireEvent.click(screen.getByRole('switch', { name: 'Show answers' }));
    const after = within(screen.getByRole('heading', { level: 3, name: QUESTION })).getByRole(
      'button',
    );
    expect(after.getAttribute('aria-expanded')).toBe('false');
    fireEvent.click(screen.getByRole('switch', { name: 'Show answers' }));
  });
});
