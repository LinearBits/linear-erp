// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import { RecordLoadFailed } from './RecordLoadFailed';

afterEach(cleanup);

const reload = vi.fn();
const show = (errorStatus: number | null) =>
  render(
    <MemoryRouter>
      <RecordLoadFailed
        noun="price list"
        record={{ error: 'Server said no', errorStatus, reload }}
        back={{ to: '/erp/sales/price-lists', label: 'All price lists' }}
      />
    </MemoryRouter>,
  );

it('says a record is gone and links back to its list', () => {
  show(404);
  expect(screen.getByText('This price list was not found')).toBeTruthy();
  expect(screen.getByRole('link', { name: 'All price lists' }).getAttribute('href')).toBe(
    '/erp/sales/price-lists',
  );
  expect(screen.queryByRole('button')).toBeNull();
});

it('offers another try for any other failure', () => {
  show(500);
  expect(screen.getByText('Could not load this price list.')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: /try again|retry/i }));
  expect(reload).toHaveBeenCalledTimes(1);
});
