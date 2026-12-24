/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { FileTextIcon } from 'lucide-react';
import { afterEach, describe, expect, it } from 'vitest';
import { CollapsibleDetailSection, DetailSectionHeader } from './CollapsibleDetailSection';

afterEach(cleanup);

describe('studio/data components', () => {
  it('CollapsibleDetailSection toggles content and renders summary', () => {
    render(
      <CollapsibleDetailSection
        title="Audit metadata"
        icon={FileTextIcon}
        summary="4 keys"
        defaultOpen={false}
      >
        <p>Section details</p>
      </CollapsibleDetailSection>,
    );
    expect(screen.queryByText('Section details')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Audit metadata/i }));
    expect(screen.getByText('Section details')).toBeTruthy();

    render(<DetailSectionHeader title="Standalone" summary="OK" />);
    expect(screen.getByText('Standalone')).toBeTruthy();
  });
});
