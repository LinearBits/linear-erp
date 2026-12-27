import { describe, expect, it } from 'vitest';
import {
  customizePath,
  designerPath,
  errorText,
  newPartialPath,
  templateRecordPath,
} from './requests';

describe('template paths', () => {
  it('opens the designer on a saved template, or on a copy of the standard layout', () => {
    expect(designerPath('invoice', 'a b')).toBe(
      '/erp/templates/designer?kind=invoice&template=a%20b',
    );
    expect(designerPath('quotation', null)).toBe(
      '/erp/templates/designer?kind=quotation&from=standard',
    );
    expect(customizePath('invoice', 'starter-invoice-bold')).toBe(
      '/erp/templates/designer?kind=invoice&from=starter-invoice-bold',
    );
  });

  it('points at a template record and at the new-partial form', () => {
    expect(templateRecordPath('t/1')).toBe('/erp/templates/documents?record=t%2F1');
    expect(newPartialPath()).toBe('/erp/templates/designer#your-partials');
  });

  it('falls back when an error carries no message', () => {
    expect(errorText(new Error('Denied'), 'Could not save.')).toBe('Denied');
    expect(errorText(new Error(''), 'Could not save.')).toBe('Could not save.');
    expect(errorText('nope', 'Could not save.')).toBe('Could not save.');
  });
});
