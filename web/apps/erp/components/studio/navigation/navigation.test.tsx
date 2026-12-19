/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CollapsibleCardSection } from './CollapsibleCardSection';
import {
  DialogDisclosure,
  DialogDisclosureContent,
  DialogDisclosureTrigger,
} from './DialogDisclosure';
import { NavMenu, NavMenuItem } from './NavMenu';
import { SkipToContent } from './SkipToContent';
import { flattenTreeNodes, TreeView } from './TreeView';

afterEach(cleanup);

describe('studio/navigation components', () => {
  it('TreeView expands branches and selects nodes via click and keyboard', () => {
    const data = [
      {
        id: 'assets',
        name: 'Assets',
        children: [{ id: 'cash', name: 'Cash' }],
      },
      { id: 'liabilities', name: 'Liabilities' },
    ];
    expect(flattenTreeNodes(data, new Set(['assets']))).toHaveLength(3);

    const onSelect = vi.fn();
    render(<TreeView data={data} onSelect={onSelect} ariaLabel="Chart of accounts" />);
    expect(screen.queryByText('Cash')).toBeNull();
    const assetsRow = screen.getByRole('treeitem', { name: 'Assets' });
    fireEvent.keyDown(assetsRow, { key: 'ArrowRight' });
    expect(screen.getByRole('treeitem', { name: 'Cash' })).toBeTruthy();
    fireEvent.click(screen.getByRole('treeitem', { name: 'Cash' }));
    expect(onSelect).toHaveBeenCalledWith(expect.objectContaining({ id: 'cash' }));
  });

  it('NavMenu marks active item with aria-current="page"', () => {
    render(
      <NavMenu ariaLabel="Billing sections">
        <NavMenuItem active>
          <a href="#overview">Overview</a>
        </NavMenuItem>
        <NavMenuItem active={false}>
          <a href="#invoices">Invoices</a>
        </NavMenuItem>
      </NavMenu>,
    );
    expect(screen.getAllByRole('listitem')[0]?.getAttribute('aria-current')).toBe('page');
    expect(screen.getAllByRole('listitem')[1]?.getAttribute('aria-current')).toBeNull();
  });

  it('SkipToContent renders link targeting main landmark', () => {
    render(<SkipToContent href="#main" />);
    expect(screen.getByRole('link', { name: 'Skip to content' }).getAttribute('href')).toBe(
      '#main',
    );
  });

  it('CollapsibleCardSection expands description and body', () => {
    render(
      <CollapsibleCardSection title="Advanced" description="Extra metadata">
        <p>Webhook secret</p>
      </CollapsibleCardSection>,
    );
    expect(screen.queryByText('Webhook secret')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Advanced' }));
    expect(screen.getByText('Extra metadata')).toBeTruthy();
    expect(screen.getByText('Webhook secret')).toBeTruthy();
  });

  it('DialogDisclosure toggles compound content', () => {
    render(
      <DialogDisclosure>
        <DialogDisclosureTrigger>Impact summary</DialogDisclosureTrigger>
        <DialogDisclosureContent>
          <p>Affects 3 warehouses</p>
        </DialogDisclosureContent>
      </DialogDisclosure>,
    );
    expect(screen.queryByText('Affects 3 warehouses')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Impact summary' }));
    expect(screen.getByText('Affects 3 warehouses')).toBeTruthy();
  });
});
