// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { PackageIcon } from 'lucide-react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import './base';
import { StudioFrame } from './StudioFrame';

beforeAll(() => {
  window.matchMedia ??= ((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  })) as typeof window.matchMedia;
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function Broken(): never {
  throw new Error('The list fell over');
}

describe('StudioFrame', () => {
  it('keeps a crashed screen inside the page frame, with a backup and a way home', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    render(
      <MemoryRouter basename="/erp" initialEntries={['/erp/price-tags/products']}>
        <StudioFrame page="products" icon={PackageIcon}>
          {() => <Broken />}
        </StudioFrame>
      </MemoryRouter>,
    );
    expect(screen.getByRole('heading', { level: 1, name: 'Products' })).toBeTruthy();
    expect(screen.getByRole('heading', { name: /This page couldn.t be displayed/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Download a backup of this project' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Go to dashboard' })).toBeTruthy();
    expect(screen.getByText('The list fell over')).toBeTruthy();
  });
});
