/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { CopyIcon, CheckIcon, PlusIcon } from 'lucide-react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ActionCard } from './ActionCard';
import { AnimatedCounter, formatCounterValue } from './AnimatedCounter';
import { AvatarStack, getAvatarInitials } from './AvatarStack';
import { CardButton } from './CardButton';
import { CrossfadeIcon } from './CrossfadeIcon';
import { StatusIcon } from './StatusIcon';

afterEach(cleanup);

describe('studio/display components', () => {
  it('AnimatedCounter formats integers and percentages cleanly', () => {
    expect(formatCounterValue(1250, 1250, false)).toBe('1,250');
    expect(formatCounterValue(42, 1250, false)).toBe('0,042');
    expect(formatCounterValue(13.4, 13.4, true, '+')).toBe('+13.4%');
    render(<AnimatedCounter value={500} durationMs={0} />);
    expect(screen.getByText('500')).toBeTruthy();
  });

  it('CrossfadeIcon switches active/inactive visibility classes', () => {
    const { container } = render(
      <CrossfadeIcon active activeIcon={CheckIcon} inactiveIcon={CopyIcon} />,
    );
    const svgs = container.querySelectorAll('svg');
    expect(svgs).toHaveLength(2);
    expect(svgs[0]?.getAttribute('class')).toContain('opacity-100');
    expect(svgs[1]?.getAttribute('class')).toContain('opacity-0');
  });

  it('ActionCard renders clickable action button', () => {
    const onClick = vi.fn();
    render(
      <ActionCard
        icon={<PlusIcon />}
        title="Add SKU"
        description="Create catalog item"
        onClick={onClick}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: /Add SKU/i }));
    expect(onClick).toHaveBeenCalledOnce();
  });

  it('CardButton supports links and buttons with footer slot', () => {
    render(
      <CardButton
        title="Payroll run"
        description="December cycle"
        footer={<span>Due Dec 31</span>}
        href="/erp/payroll"
      />,
    );
    const link = screen.getByRole('link', { name: /Payroll run/i });
    expect(link.getAttribute('href')).toBe('/erp/payroll');
    expect(screen.getByText('Due Dec 31')).toBeTruthy();
  });

  it('StatusIcon renders all semantic variants', () => {
    const variants = ['default', 'success', 'warning', 'destructive'] as const;
    const { container } = render(
      <div>
        {variants.map((v) => (
          <StatusIcon key={v} variant={v} />
        ))}
      </div>,
    );
    expect(container.querySelectorAll('svg')).toHaveLength(4);
  });

  it('AvatarStack caps visible avatars and shows overflow count', () => {
    expect(getAvatarInitials('Sara Ali Hassan')).toBe('SA');
    render(
      <AvatarStack
        maxVisible={2}
        avatars={[{ name: 'Sara Ali' }, { name: 'Omar Khan' }, { name: 'Mona Zaki' }]}
      />,
    );
    expect(screen.getByText('SA')).toBeTruthy();
    expect(screen.getByText('OK')).toBeTruthy();
    expect(screen.getByText('+1')).toBeTruthy();
  });
});
