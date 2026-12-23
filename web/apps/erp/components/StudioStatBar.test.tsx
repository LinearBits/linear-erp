/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { PlusIcon, UsersIcon } from 'lucide-react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { StudioFilterPills, StudioQuickActions, StudioStatBar } from './StudioStatBar';

afterEach(cleanup);

describe('StudioStatBar', () => {
  it('renders static, link, and toggle items', () => {
    const onToggle = vi.fn();
    render(
      <MemoryRouter>
        <StudioStatBar
          label="Store stats"
          items={[
            { id: 'total', label: 'Total', value: 42 },
            {
              id: 'active',
              label: 'Active',
              value: 38,
              tone: 'good',
              active: true,
              onClick: onToggle,
            },
            { id: 'staff', label: 'Staff', value: 6, icon: UsersIcon, to: '/erp/hr' },
          ]}
        />
      </MemoryRouter>,
    );

    expect(screen.getByRole('region', { name: 'Store stats' })).toBeTruthy();
    expect(screen.getByText('42')).toBeTruthy();
    const toggle = screen.getByRole('button', { name: /Active/ });
    expect(toggle.getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(toggle);
    expect(onToggle).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('link', { name: /Staff/ }).getAttribute('href')).toBe('/erp/hr');
  });

  it('returns null when empty', () => {
    const { container } = render(<StudioStatBar items={[]} />);
    expect(container.firstChild).toBeNull();
  });
});

describe('StudioFilterPills', () => {
  it('switches active filter and shows counts', () => {
    const onChange = vi.fn();
    render(
      <StudioFilterPills
        label="Filter staff"
        value="all"
        onChange={onChange}
        options={[
          { value: 'all', label: 'All', count: 12 },
          { value: 'missing', label: 'No PIN', count: 3, tone: 'warn' },
        ]}
      />,
    );

    expect(screen.getByRole('button', { name: /All/ }).getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: /No PIN/ }));
    expect(onChange).toHaveBeenCalledWith('missing');
  });
});

describe('StudioQuickActions', () => {
  it('renders action buttons and links', () => {
    const onNew = vi.fn();
    render(
      <MemoryRouter>
        <StudioQuickActions
          actions={[
            { id: 'new', label: 'New', icon: PlusIcon, onClick: onNew, primary: true, kbd: 'n' },
            { id: 'hr', label: 'Team', icon: UsersIcon, to: '/erp/hr' },
          ]}
        />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('button', { name: /New/ }));
    expect(onNew).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('link', { name: 'Team' }).getAttribute('href')).toBe('/erp/hr');
  });
});
