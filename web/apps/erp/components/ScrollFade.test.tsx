/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { ScrollFade } from './ScrollFade';

afterEach(cleanup);

describe('ScrollFade', () => {
  it('renders an overflow scroll container with the erp-scroll-fade slot', () => {
    render(
      <ScrollFade aria-label="Status filters">
        <button type="button" aria-pressed="true">
          All
        </button>
        <button type="button">Active</button>
      </ScrollFade>,
    );
    const el = screen.getByLabelText('Status filters');
    expect(el.getAttribute('data-slot')).toBe('scroll-fade');
    expect(el.className).toContain('erp-scroll-fade');
  });
});
