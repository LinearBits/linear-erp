// @vitest-environment happy-dom
import { useRef } from 'react';
import { cleanup, render } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useFitToScroller } from './useFitToScroller';

function Panel({ enabled = true }: { readonly enabled?: boolean }) {
  const ref = useRef<HTMLDivElement>(null);
  useFitToScroller(ref, enabled);
  return <div ref={ref} data-testid="panel" />;
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function renderInBody(height: number, enabled = true) {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(height);
  const { getByTestId } = render(
    <div className="erp-page__body" style={{ paddingTop: '12px', paddingBottom: '12px' }}>
      <Panel enabled={enabled} />
    </div>,
  );
  return getByTestId('panel');
}

describe('useFitToScroller', () => {
  it('caps the panel to the scrolling body, less its padding', () => {
    expect(renderInBody(700).style.getPropertyValue('--pos-fit-height')).toBe('676px');
  });

  it('never goes below the minimum height', () => {
    expect(renderInBody(100).style.getPropertyValue('--pos-fit-height')).toBe('240px');
  });

  it('does nothing while disabled', () => {
    expect(renderInBody(700, false).style.getPropertyValue('--pos-fit-height')).toBe('');
  });
});
