// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { StopEmailsPage } from './StopEmailsPage';

vi.mock('@erp/platform/stopEmailsApi', () => ({
  fetchStopEmailsLink: vi.fn(async () => {
    throw new Error('invalid token');
  }),
  stopEmails: vi.fn(),
}));

afterEach(cleanup);

describe('StopEmailsPage malformed hash handling', () => {
  it('renders cleanly instead of throwing URIError on malformed percent-encoding in the URL hash', () => {
    render(
      <MemoryRouter initialEntries={['/erp/stop-emails#%E0%A4%A']}>
        <StopEmailsPage />
      </MemoryRouter>,
    );
    expect(screen.getByRole('heading', { name: 'Stop these emails' })).toBeTruthy();
  });
});
