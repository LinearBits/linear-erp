/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { OperatorSymbolBadge } from './OperatorSymbolBadge';

afterEach(cleanup);

describe('OperatorSymbolBadge', () => {
  it('renders operator glyphs with accessible descriptions', () => {
    render(
      <div>
        <OperatorSymbolBadge operator="eq" />
        <OperatorSymbolBadge operator="in" />
        <OperatorSymbolBadge operator="gte" />
        <OperatorSymbolBadge operator="isNull" />
      </div>,
    );
    expect(screen.getByLabelText('equals').textContent).toBe('=');
    expect(screen.getByLabelText('is in list').textContent).toBe('∈');
    expect(screen.getByLabelText('greater than or equal to').textContent).toBe('≥');
    expect(screen.getByLabelText('is empty').textContent).toBe('∅');
  });
});
