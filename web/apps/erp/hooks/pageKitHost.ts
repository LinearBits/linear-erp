import { setDefaultPageKitHost, type PageKitHost } from '@linearbits/sdk/ui';
import { reloadOnceForStaleChunk } from '@/lib/runtime/staleChunkRecovery';
import { reportCrash } from '@/lib/telemetry/crashReporter';
import { readErpPrefs, subscribeErpPrefs, updateErpPrefs, withScreenPref } from './useErpPrefs';

/**
 * The SDK page kit's host inside the ERP: the viewer's ERP preferences (synced
 * per account) and the ERP crash reporter. Installed as the kit's default on
 * import, so ERP screens and their tests need no provider. The shell adds
 * `ErpPage` as the frame (see `shell/pageKitFrame.tsx`).
 */
export const erpPageKitHost: PageKitHost = {
  prefs: {
    subscribe: subscribeErpPrefs,
    getSnapshot: readErpPrefs,
    setFlag: (flag, value) =>
      updateErpPrefs((prefs) => (prefs[flag] === value ? prefs : { ...prefs, [flag]: value })),
    setScreenPref: (screenKey, key, value) =>
      updateErpPrefs((prefs) => withScreenPref(prefs, screenKey, key, value)),
  },
  onPanelCrash: (error, { what, componentStack }) => {
    if (reloadOnceForStaleChunk(error)) return;
    reportCrash(error, {
      where: 'erp-panel',
      tags: { panel: what },
      extra: { componentStack },
    });
  },
  onPanelRetry: reloadOnceForStaleChunk,
};

setDefaultPageKitHost(erpPageKitHost);
