import { createContext, useContext } from 'react';

/** Chrome actions a screen inside the layout may trigger (palette, shortcuts, role inspector). */
export interface ErpChrome {
  readonly openPalette: () => void;
  readonly openShortcuts: () => void;
  readonly openRoleAccess: () => void;
}

const noop = () => undefined;

export const ErpChromeContext = createContext<ErpChrome>({
  openPalette: noop,
  openShortcuts: noop,
  openRoleAccess: noop,
});

export function useErpChrome(): ErpChrome {
  return useContext(ErpChromeContext);
}
