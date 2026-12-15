/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { LoadingOpacity } from './LoadingOpacity';

afterEach(cleanup);

describe('LoadingOpacity', () => {
  it('sets aria-busy and shows spinner status only while loading', () => {
    const { rerender } = render(
      <LoadingOpacity loading={false}>
        <p>Table body</p>
      </LoadingOpacity>,
    );
    expect(screen.queryByRole('status')).toBeNull();

    rerender(
      <LoadingOpacity loading label="Updating rows…">
        <p>Table body</p>
      </LoadingOpacity>,
    );
    expect(screen.getByRole('status').textContent).toContain('Updating rows…');
    expect(document.querySelector('[aria-busy="true"]')).toBeTruthy();
  });
});
