/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigationType } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { usePageParam } from './urlParams';

function Probe() {
  const [page, setPage] = usePageParam();
  const location = useLocation();
  const navigation = useNavigationType();
  return (
    <>
      <output aria-label="Page">{page}</output>
      <button tabIndex={0} type="button" onClick={() => setPage(4)}>
        Page 4
      </button>
      <button tabIndex={0} type="button" onClick={() => setPage(1)}>
        Page 1
      </button>
      <output aria-label="Query">{location.search}</output>
      <output aria-label="Navigation">{navigation}</output>
    </>
  );
}

const renderAt = (path: string) =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <Probe />
    </MemoryRouter>,
  );

afterEach(cleanup);

describe('usePageParam', () => {
  it.each([
    ['/list?page=3', '3'],
    ['/list?page=0', '1'],
    ['/list?page=x', '1'],
    ['/list', '1'],
  ])('reads %s as page %s', (path, page) => {
    renderAt(path);
    expect(screen.getByLabelText('Page').textContent).toBe(page);
  });

  it('writes a later page in place, keeps other params, and drops the param on page one', () => {
    renderAt('/list?q=old&status=active');
    fireEvent.click(screen.getByRole('button', { name: 'Page 4' }));
    expect(screen.getByLabelText('Query').textContent).toBe('?q=old&status=active&page=4');
    expect(screen.getByLabelText('Navigation').textContent).toBe('REPLACE');
    fireEvent.click(screen.getByRole('button', { name: 'Page 1' }));
    expect(screen.getByLabelText('Query').textContent).toBe('?q=old&status=active');
  });
});
