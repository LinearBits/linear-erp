// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { AppConfirmDialogHost } from '@/shell/chrome/AppConfirmDialogHost';
import { emptyDoc } from '../../store/defaults';
import { listProjects, saveProject } from '../../store/persistence';
import { useProjectStore } from '../../store/projectStore';
import { ProjectSettingsDialog } from '../editor/ProjectSettingsDialog';
import { ProjectInspector } from './ProjectInspector';

const browserConfirm = vi.fn(() => true);

beforeEach(() => {
  window.localStorage.clear();
  vi.stubGlobal('confirm', browserConfirm);
  const older = emptyDoc('Old offers');
  saveProject(older);
  useProjectStore.getState().loadDoc(emptyDoc('Current'));
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  browserConfirm.mockClear();
});

const names = () => listProjects().map((project) => project.name);
it.each([
  ['the inspector', <ProjectInspector key="inspector" />, 'Delete project'],
  [
    'project settings',
    <ProjectSettingsDialog key="settings" open initialTab="storage" onClose={() => undefined} />,
    'Delete',
  ],
])(
  'asks before deleting a project from %s, and deletes only after a yes',
  async (_, ui, action) => {
    render(
      <>
        {ui}
        <AppConfirmDialogHost />
      </>,
    );
    const askDelete = () =>
      fireEvent.click(
        within(screen.getByText('Old offers').closest('li')!).getByRole('button', { name: action }),
      );
    askDelete();
    const dialog = await screen.findByRole('alertdialog', { name: 'Delete “Old offers”?' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
    expect(names()).toContain('Old offers');

    askDelete();
    fireEvent.click(
      within(await screen.findByRole('alertdialog')).getByRole('button', {
        name: 'Delete project',
      }),
    );
    await waitFor(() => expect(names()).not.toContain('Old offers'));
    expect(browserConfirm).not.toHaveBeenCalled();
  },
);

it('keeps the variable value being typed when Escape closes project settings', () => {
  useProjectStore.getState().addVariable('campaign', 'Old name');
  const onClose = vi.fn();
  render(<ProjectSettingsDialog open initialTab="variables" onClose={onClose} />);
  const field = screen.getByDisplayValue('Old name');
  act(() => field.focus());
  fireEvent.change(field, { target: { value: 'New name' } });
  act(() => void fireEvent.keyDown(field, { key: 'Escape' }));
  expect(onClose).toHaveBeenCalledTimes(1);
  expect(JSON.stringify(useProjectStore.getState().settings)).toContain('New name');
});
