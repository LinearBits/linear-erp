// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  resetAccountCloudStorageForTests,
  setAccountCloudSyncTestMode,
} from '@/lib/persistence/accountCloudStorage';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { RuntimeProvider } from '@/lib/runtime/RuntimeContext';
import { publishAccountSession, resetAccountSessionForTests } from '@/lib/session/accountSession';
import { emptyDoc } from '../../store/defaults';
import { uploadProject } from '../../store/projectCloud';
import { useProjectStore } from '../../store/projectStore';
import type { ProjectDoc } from '../../lib/types';
import { LocalOnlyNotice } from './LocalOnlyNotice';

let runtime: AppRuntime;

/** Uploads a saved project and waits for the cloud's answer. */
async function upload(doc: ProjectDoc): Promise<void> {
  uploadProject(doc, [], () => true, runtime);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(15_000);
  });
}

function tooLarge(name: string): ProjectDoc {
  const doc = emptyDoc(name);
  doc.products = {
    photo: { id: 'photo', name: 'Photo', price: 100, imageSrc: 'A'.repeat(600_000) },
  };
  return doc;
}

beforeEach(() => {
  runtime = createAppRuntime();
  vi.useFakeTimers();
  resetAccountSessionForTests();
  publishAccountSession({ id: 'account-a', anonymous: false });
  const answer = {
    ok: true,
    status: 200,
    headers: new Headers({ ETag: '"absent"' }),
    json: async () => ({ value: null }),
  };
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => answer),
  );
  setAccountCloudSyncTestMode(true);
});

afterEach(() => {
  cleanup();
  resetAccountCloudStorageForTests();
  resetAccountSessionForTests();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe('LocalOnlyNotice', () => {
  it('says that a project too large to sync is saved on this device only', async () => {
    const huge = tooLarge('Photo wall');
    useProjectStore.getState().loadDoc(huge);
    render(
      <RuntimeProvider runtime={runtime}>
        <LocalOnlyNotice />
      </RuntimeProvider>,
    );
    expect(screen.queryByRole('status')).toBeNull();

    await upload(huge);
    expect(screen.getByRole('status').textContent).toContain(
      'This project is saved on this device only because it is too large to sync.',
    );

    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
    expect(screen.queryByRole('status')).toBeNull();
    await upload({ ...huge, meta: { ...huge.meta, updatedAt: '2026-06-01T00:00:00.000Z' } });
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('says nothing about a project that synced, or about one that is not open', async () => {
    const small = emptyDoc('Shelf edge');
    useProjectStore.getState().loadDoc(small);
    render(
      <RuntimeProvider runtime={runtime}>
        <LocalOnlyNotice />
      </RuntimeProvider>,
    );
    await upload(small);
    await upload(tooLarge('Somewhere else'));
    expect(screen.queryByRole('status')).toBeNull();
  });
});
