// @vitest-environment happy-dom
import { render } from '@testing-library/react';
import type { ReactNode } from 'react';
import { expect, it, vi } from 'vitest';
import { ToolLoading, ToolPage } from './ToolPage';
import { TOOLS } from './tools';

const { load, stop, save } = vi.hoisted(() => ({
  load: vi.fn(),
  stop: vi.fn(),
  save: vi.fn(),
}));
vi.mock('./storage', () => ({ subscribeDevToolsCloudHydration: load, syncDevToolsToCloud: save }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));

it('loads saved tools once and never writes defaults while the board stylesheet loads', () => {
  load.mockReturnValue(stop);
  const view = render(<ToolLoading meta={TOOLS.epoch} />);
  window.dispatchEvent(new Event('pagehide'));
  expect(load).not.toHaveBeenCalled();
  expect(save).not.toHaveBeenCalled();

  view.rerender(
    <ToolPage meta={TOOLS.epoch} actions={null}>
      Board
    </ToolPage>,
  );
  expect(load).toHaveBeenCalledTimes(1);
  expect(save).not.toHaveBeenCalled();
  view.unmount();
  expect(stop).toHaveBeenCalledTimes(1);
  expect(save).toHaveBeenCalledTimes(1);
  window.dispatchEvent(new Event('pagehide'));
  expect(save).toHaveBeenCalledTimes(1);
});
