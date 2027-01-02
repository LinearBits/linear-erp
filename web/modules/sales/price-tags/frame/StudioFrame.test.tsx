// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { PackageIcon } from 'lucide-react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { emptyDoc } from '../store/defaults';
import './base';
import * as studioSession from './studioSession';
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

  it('preserves conflict merge choices across parent re-renders', () => {
    const base = emptyDoc();
    vi.spyOn(studioSession, 'conflictState').mockReturnValue({
      conflict: { kind: 'changed', id: 'p1', baseUpdatedAt: '1', storedUpdatedAt: '2' },
      keepFailed: false,
    });
    vi.spyOn(studioSession, 'loadConflictPair').mockImplementation(() => ({
      local: {
        ...base,
        nodes: [
          {
            id: 'n1',
            type: 'label',
            position: { x: 0, y: 0 },
            data: {
              name: 'My label',
              templateId: null,
              size: { widthMm: 50, heightMm: 30, sizeId: null },
              productId: null,
              background: { kind: 'solid', color: '#ffffff' },
              elements: [],
            },
          },
        ],
      },
      remote: {
        ...base,
        nodes: [
          {
            id: 'n1',
            type: 'label',
            position: { x: 0, y: 0 },
            data: {
              name: 'Server label',
              templateId: null,
              size: { widthMm: 50, heightMm: 30, sizeId: null },
              productId: null,
              background: { kind: 'solid', color: '#ffffff' },
              elements: [],
            },
          },
        ],
      },
    }));

    const view = render(
      <MemoryRouter basename="/erp" initialEntries={['/erp/price-tags/products']}>
        <StudioFrame page="products" icon={PackageIcon} description="First">
          {(banner) => <>{banner}</>}
        </StudioFrame>
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Compare & merge' }));
    const group = screen.getByRole('group', { name: 'Resolution for My label' });
    const keepBoth = group.querySelectorAll('button')[2]!;
    fireEvent.click(keepBoth);
    expect(within(group).getAllByRole('button')[2]!.getAttribute('aria-pressed')).toBe('true');

    view.rerender(
      <MemoryRouter basename="/erp" initialEntries={['/erp/price-tags/products']}>
        <StudioFrame page="products" icon={PackageIcon} description="Second">
          {(banner) => <>{banner}</>}
        </StudioFrame>
      </MemoryRouter>,
    );
    const groupAfter = screen.getByRole('group', { name: 'Resolution for My label' });
    expect(within(groupAfter).getAllByRole('button')[2]!.getAttribute('aria-pressed')).toBe('true');
  });
});
