/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  appendTemplateText,
  DocumentTextTemplates,
  SALES_DOCUMENT_TEMPLATES,
} from './DocumentTextTemplates';

afterEach(cleanup);

describe('DocumentTextTemplates', () => {
  it('appends clauses without duplicating an already-present snippet', () => {
    const first = SALES_DOCUMENT_TEMPLATES[0]!;
    const second = SALES_DOCUMENT_TEMPLATES[1]!;
    const once = appendTemplateText('', first.text);
    expect(once).toBe(first.text);
    expect(appendTemplateText(once, first.text)).toBe(first.text);
    expect(appendTemplateText(once, second.text)).toBe(`${first.text}\n${second.text}`);
  });

  it('inserts template text on click and marks applied templates pressed', () => {
    const onChange = vi.fn();
    const { rerender } = render(<DocumentTextTemplates value="" onChange={onChange} />);
    const btn = screen.getByRole('button', { name: 'Validity' });
    expect(btn.getAttribute('aria-pressed')).toBe('false');

    fireEvent.click(btn);
    expect(onChange).toHaveBeenCalledWith(SALES_DOCUMENT_TEMPLATES[0]!.text);

    rerender(
      <DocumentTextTemplates value={SALES_DOCUMENT_TEMPLATES[0]!.text} onChange={onChange} />,
    );
    expect(screen.getByRole('button', { name: 'Validity' }).getAttribute('aria-pressed')).toBe(
      'true',
    );
  });
});
