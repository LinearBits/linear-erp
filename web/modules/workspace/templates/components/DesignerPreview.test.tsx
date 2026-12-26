// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PreviewState } from '../hooks/useLivePreview';
import { DesignerPreview } from './DesignerPreview';

afterEach(cleanup);

function Designer({ preview }: { readonly preview: PreviewState }) {
  return (
    <>
      <textarea aria-label="Template markup" />
      <DesignerPreview preview={preview} live width="page" onWidth={vi.fn()} onRender={vi.fn()} />
    </>
  );
}

describe('DesignerPreview', () => {
  it('reports a failed render without taking focus from the markup', () => {
    const view = render(<Designer preview={{ html: '', error: null, busy: false }} />);
    const markup = screen.getByRole('textbox', { name: 'Template markup' });
    markup.focus();

    view.rerender(
      <Designer preview={{ html: '', error: 'Parse error on line 2.', busy: false }} />,
    );
    expect(screen.getByRole('status').textContent).toBe('Parse error on line 2.');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(document.activeElement).toBe(markup);

    view.rerender(
      <Designer preview={{ html: '', error: 'Parse error on line 3.', busy: false }} />,
    );
    expect(document.activeElement).toBe(markup);
  });
});
