// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { AppConfirmDialogHost } from '@/shell/chrome/AppConfirmDialogHost';
import { emptyDoc } from '../../store/defaults';
import { listProjects, saveProject } from '../../store/persistence';
import { useProjectStore } from '../../store/projectStore';
import { ProjectInspector } from './ProjectInspector';

const browserConfirm = vi.fn(() => true);

beforeEach(() => {
  window.localStorage.clear();
  vi.stubGlobal('confirm', browserConfirm);
  const older = emptyDoc('Old offers');
  saveProject(older);
  useProjectStore.getState().loadDoc(emptyDoc('Current'));
  render(
    <>
      <ProjectInspector />
      <AppConfirmDialogHost />
    </>,
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  browserConfirm.mockClear();
});

const names = () => listProjects().map((project) => project.name);
const askDelete = () =>
  fireEvent.click(
    within(screen.getByText('Old offers').closest('li')!).getByRole('button', {
      name: 'Delete project',
    }),
  );

it('asks in the app before deleting a project, and deletes only after a yes', async () => {
  askDelete();
  const dialog = await screen.findByRole('alertdialog', { name: 'Delete “Old offers”?' });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
  await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
  expect(names()).toContain('Old offers');

  askDelete();
  fireEvent.click(
    within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Delete project' }),
  );
  await waitFor(() => expect(names()).not.toContain('Old offers'));
  expect(browserConfirm).not.toHaveBeenCalled();
});
