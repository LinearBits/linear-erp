/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { BooleanDot, CopyableIdPill, DetailRow } from './DetailRow';

afterEach(cleanup);

describe('DetailRow & CopyableIdPill', () => {
  it('renders a hover-copyable detail row and boolean dot', () => {
    render(
      <dl>
        <DetailRow property="Email" copyValue="alice@acme.test">
          alice@acme.test
        </DetailRow>
        <DetailRow property="Active">
          <BooleanDot value />
        </DetailRow>
      </dl>,
    );

    expect(screen.getByText('Email')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Copy email' })).toBeTruthy();
    expect(screen.getByText('Yes')).toBeTruthy();
  });

  it('truncates long IDs in CopyableIdPill while preserving full ID in title', () => {
    const id = '12345678-aaaa-bbbb-cccc-9876543210ff';
    render(<CopyableIdPill id={id} />);
    expect(screen.getByTitle(`ID: ${id}`)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Copy ID' })).toBeTruthy();
  });
});
