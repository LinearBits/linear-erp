/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { StatusDot } from './StatusDot';

afterEach(cleanup);

describe('StatusDot', () => {
  it('renders pulsing semantic dot with accessible img role when labeled', () => {
    render(<StatusDot tone="good" pulse label="Live run active" />);
    const dot = screen.getByRole('img', { name: 'Live run active' });
    expect(dot.className).toContain('erp-pulse-ring');
  });
});
