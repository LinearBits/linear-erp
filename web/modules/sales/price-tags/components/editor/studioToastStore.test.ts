import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  STUDIO_TOAST_MS,
  dismissStudioToast,
  getStudioToast,
  showStudioToast,
  subscribeStudioToast,
} from './studioToastStore';

afterEach(() => dismissStudioToast());

describe('studio toast store', () => {
  it('shows one toast at a time, the newest replacing the last', () => {
    const listener = vi.fn();
    const unsubscribe = subscribeStudioToast(listener);

    const first = showStudioToast('working', 'Copying image…');
    const second = showStudioToast('success', 'Copied');
    expect(second).toBeGreaterThan(first);
    expect(getStudioToast()).toEqual({
      id: second,
      tone: 'success',
      message: 'Copied',
    });
    expect(listener).toHaveBeenCalledTimes(2);

    unsubscribe();
    showStudioToast('error', 'Nope');
    expect(listener).toHaveBeenCalledTimes(2);
  });

  it('ignores a dismiss for a toast that was already replaced', () => {
    const stale = showStudioToast('working', 'Copying image…');
    const fresh = showStudioToast('error', 'Blocked');
    dismissStudioToast(stale);
    expect(getStudioToast()?.id).toBe(fresh);
    dismissStudioToast(fresh);
    expect(getStudioToast()).toBeNull();
  });

  it('keeps working toasts up and times out the outcomes', () => {
    expect(STUDIO_TOAST_MS.working).toBeNull();
    expect(STUDIO_TOAST_MS.success).toBeGreaterThan(0);
    expect(STUDIO_TOAST_MS.error!).toBeGreaterThan(STUDIO_TOAST_MS.success!);
  });
});
