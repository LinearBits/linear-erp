/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { checkTemplatePack } from '@erp/components/templates/checkTemplatePack';
import { TERM_CATEGORIES, TERM_TEMPLATES } from '../lib/documentTerms';
import {
  appendTemplateText,
  DocumentTextTemplates,
  removeTemplateText,
  SALES_DOCUMENT_TEMPLATES,
} from './DocumentTextTemplates';

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCompany: () => ({ id: 'co-1', name: 'Nile Home Store', currency: 'EGP' }),
}));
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

  it('asks for the days and adds the term on its own line', () => {
    const onChange = vi.fn();
    render(<DocumentTextTemplates value="Thank you." onChange={onChange} />);
    fireEvent.click(screen.getByRole('button', { name: 'More terms' }));
    fireEvent.click(screen.getByRole('button', { name: 'Days to pay' }));
    fireEvent.click(screen.getByRole('button', { name: '45' }));
    fireEvent.click(screen.getByRole('button', { name: 'Add below' }));
    expect(onChange).toHaveBeenCalledWith(
      'Thank you.\nPayment is due within 45 calendar days of the invoice date.',
    );
  });

  it('offers terms that are complete and in a group', () => {
    const groups = new Set<string>(TERM_CATEGORIES.map((group) => group.id));
    expect(checkTemplatePack(TERM_TEMPLATES)).toEqual([]);
    expect(TERM_TEMPLATES.length).toBeGreaterThanOrEqual(15);
    expect(TERM_TEMPLATES.every((item) => groups.has(item.category ?? ''))).toBe(true);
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

  it('takes a clause out again and leaves other paragraphs alone', () => {
    const clause = SALES_DOCUMENT_TEMPLATES[1]!.text;
    expect(removeTemplateText(`First.\n\nSecond.\n${clause}\nLast.`, clause)).toBe(
      'First.\n\nSecond.\nLast.',
    );
    const onChange = vi.fn();
    render(<DocumentTextTemplates value={clause} onChange={onChange} />);
    fireEvent.click(screen.getByRole('button', { name: '50% advance' }));
    expect(onChange).toHaveBeenCalledWith('');
  });
});
