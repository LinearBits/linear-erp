// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntityField } from '@erp/kit/entity';

vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    'aria-invalid': ariaInvalid,
  }: {
    readonly label: string;
    readonly 'aria-invalid'?: boolean;
  }) => <input aria-label={label} aria-invalid={ariaInvalid} />,
}));

import { ExportFilterBuilder } from './ExportFilterBuilder';

afterEach(cleanup);

describe('ExportFilterBuilder', () => {
  it('passes aria-invalid to RefPicker when a ref filter rule is invalid', () => {
    const fields: readonly ErpEntityField[] = [
      { key: 'category_id', label: 'Category', type: 'ref', refEntity: 'Category' },
    ];
    render(
      <ExportFilterBuilder
        fields={fields}
        rules={[{ id: 'r1', field: 'category_id', operator: 'eq', value: '' }]}
        rawJson=""
        useRawJson={false}
        resetOnSwitch={false}
        error="Missing value"
        onRulesChange={vi.fn()}
        onRawJsonChange={vi.fn()}
        onToggleRawJson={vi.fn()}
      />,
    );
    expect(screen.getByLabelText('Filter value 1').getAttribute('aria-invalid')).toBe('true');
  });
});
