// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { Link, MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { useLeaveGuard } from './useLeaveGuard';

function Designer({ dirty }: { readonly dirty: boolean }) {
  const { leaveVia, prompt } = useLeaveGuard(dirty);
  return (
    <>
      <Link to="/erp/workflow" onClick={leaveVia('/erp/workflow')}>
        All workflows
      </Link>
      {prompt}
    </>
  );
}

function Where() {
  return <output aria-label="Location">{useLocation().pathname}</output>;
}

function renderDesigner(dirty: boolean) {
  render(
    <MemoryRouter initialEntries={['/erp/workflow/canvas/w1']}>
      <Routes>
        <Route path="/erp/workflow/canvas/:id" element={<Designer dirty={dirty} />} />
        <Route path="*" element={null} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );
}

const where = () => screen.getByRole('status', { name: 'Location' }).textContent;

afterEach(cleanup);

describe('leaving the designer', () => {
  it('goes at once while everything is saved', () => {
    renderDesigner(false);
    fireEvent.click(screen.getByRole('link', { name: 'All workflows' }));
    expect(where()).toBe('/erp/workflow');
  });

  it('asks first while there are unsaved changes, and stays on Cancel', () => {
    renderDesigner(true);
    fireEvent.click(screen.getByRole('link', { name: 'All workflows' }));
    const dialog = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    expect(dialog.textContent).toContain('Changes to this workflow have not been saved.');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(where()).toBe('/erp/workflow/canvas/w1');

    fireEvent.click(screen.getByRole('link', { name: 'All workflows' }));
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Discard changes' }),
    );
    expect(where()).toBe('/erp/workflow');
  });

  it('lets a click that opens a new tab through', () => {
    renderDesigner(true);
    fireEvent.click(screen.getByRole('link', { name: 'All workflows' }), { metaKey: true });
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });
});
