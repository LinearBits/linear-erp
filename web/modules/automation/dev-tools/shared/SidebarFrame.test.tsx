// @vitest-environment happy-dom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { BookmarkIcon, ListChecksIcon } from 'lucide-react';
import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: vi.fn() }));

import { SidebarFrame } from './SidebarShell';

const PANELS = [
  { id: 'bookmarks', label: 'Bookmarks', icon: BookmarkIcon },
  { id: 'batch', label: 'Batch converter', icon: ListChecksIcon },
] as const;

type PanelId = (typeof PANELS)[number]['id'];

function Broken(): never {
  throw new Error('panel exploded');
}

function Sidebar() {
  const [active, setActive] = useState<PanelId | null>('bookmarks');
  return (
    <>
      <SidebarFrame panels={PANELS} activePanel={active} onActivePanelChange={setActive} mounted>
        {active === 'bookmarks' ? <Broken /> : <p>Batch converter body</p>}
      </SidebarFrame>
      <p>Board stays</p>
    </>
  );
}

describe('SidebarFrame', () => {
  afterEach(cleanup);

  it('keeps a crashing tool panel inside the flyout and retries on another panel', () => {
    const quiet = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    render(<Sidebar />);
    expect(screen.getByText('Could not show the “Bookmarks” panel.')).toBeTruthy();
    expect(screen.getByText('Board stays')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Batch converter' }));
    expect(screen.getByText('Batch converter body')).toBeTruthy();
    expect(screen.queryByText(/Could not show/)).toBeNull();
    quiet.mockRestore();
  });
});
