/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { RecordLogicDecisionHints } from './RecordLogicDecisionHints';

afterEach(cleanup);

describe('RecordLogicDecisionHints', () => {
  it('renders nothing when no rule decisions exist on the record', () => {
    const { container } = render(
      <MemoryRouter>
        <RecordLogicDecisionHints record={{ id: '1', name: 'Plain' }} />
      </MemoryRouter>,
    );
    expect(container.firstChild).toBeNull();
  });

  it('renders clickable rule provenance chips from raw_payload.logic_applied', () => {
    render(
      <MemoryRouter>
        <RecordLogicDecisionHints
          record={{
            id: 'inv-1',
            raw_payload: {
              logic_applied: {
                decisions: [
                  {
                    key: 'tax.vat_exemption',
                    source: 'company',
                    revision: 4,
                    outcome: 'Zero-rated',
                  },
                ],
              },
            },
          }}
        />
      </MemoryRouter>,
    );
    const link = screen.getByRole('link', { name: /Tax Vat Exemption/i });
    expect(link.getAttribute('href')).toContain(
      '/erp/workflow/logic-studio?rule=tax.vat_exemption',
    );
    expect(link.textContent).toContain('Zero-rated');
    expect(link.textContent).toContain('r4');
  });
});
