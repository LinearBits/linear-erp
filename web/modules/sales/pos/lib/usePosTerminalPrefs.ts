import { useCallback, useEffect, useState } from 'react';
import { useErpResource } from '@erp-platform/api/useErpResource';
import {
  fetchPosTerminalConfig,
  savePosTerminalConfig,
  type PosTerminalConfigData,
} from './posTerminalConfigApi';

export type CatalogDensity = 'ultra' | 'standard' | 'list';
export type CartSide = 'left' | 'right';

export interface PosTerminalPrefs {
  readonly favoriteProducts: readonly string[];
  readonly catalogDensity: CatalogDensity;
  readonly cartSide: CartSide;
  readonly soundEnabled: boolean;
  readonly safeDropThreshold: number;
}

const DEFAULT_PREFS: PosTerminalPrefs = {
  favoriteProducts: [],
  catalogDensity: 'ultra',
  cartSide: 'left',
  soundEnabled: false,
  safeDropThreshold: 0,
};

function cacheKey(registerId: string): string {
  return `erp:pos:terminal-prefs:${registerId || 'default'}`;
}

function readCached(registerId: string): PosTerminalPrefs {
  if (typeof window === 'undefined') return DEFAULT_PREFS;
  try {
    const raw = window.localStorage.getItem(cacheKey(registerId));
    if (!raw) return DEFAULT_PREFS;
    const parsed = JSON.parse(raw) as Partial<PosTerminalPrefs>;
    return {
      favoriteProducts: Array.isArray(parsed.favoriteProducts)
        ? parsed.favoriteProducts.filter((v): v is string => typeof v === 'string' && v.trim() !== '')
        : [],
      catalogDensity:
        parsed.catalogDensity === 'standard' || parsed.catalogDensity === 'list'
          ? parsed.catalogDensity
          : 'ultra',
      cartSide: parsed.cartSide === 'right' ? 'right' : 'left',
      soundEnabled: parsed.soundEnabled === true,
      safeDropThreshold:
        typeof parsed.safeDropThreshold === 'number' &&
        Number.isFinite(parsed.safeDropThreshold) &&
        parsed.safeDropThreshold >= 0
          ? parsed.safeDropThreshold
          : 0,
    };
  } catch {
    return DEFAULT_PREFS;
  }
}

function writeCached(registerId: string, prefs: PosTerminalPrefs): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(cacheKey(registerId), JSON.stringify(prefs));
  } catch {
    // Private browsing or quota exceeded.
  }
}

function parseServerConfig(config: PosTerminalConfigData | null | undefined, fallback: PosTerminalPrefs): PosTerminalPrefs {
  if (!config) return fallback;
  const favs = Array.isArray(config.favoriteProducts) ? config.favoriteProducts : fallback.favoriteProducts;
  const disp = config.displaySettings ?? {};
  const pay = config.paymentSettings ?? {};
  const rawDensity = disp['catalog_density'];
  const catalogDensity: CatalogDensity =
    rawDensity === 'ultra' || rawDensity === 'standard' || rawDensity === 'list'
      ? rawDensity
      : fallback.catalogDensity;
  const rawSide = disp['cart_side'];
  const cartSide: CartSide =
    rawSide === 'right' || rawSide === 'left' ? rawSide : fallback.cartSide;
  const soundEnabled =
    typeof disp['sound_enabled'] === 'boolean' ? disp['sound_enabled'] : fallback.soundEnabled;
  const rawThreshold = Number(pay['safe_drop_threshold']);
  const safeDropThreshold =
    Number.isFinite(rawThreshold) && rawThreshold >= 0
      ? rawThreshold
      : fallback.safeDropThreshold;
  return {
    favoriteProducts: favs,
    catalogDensity,
    cartSide,
    soundEnabled,
    safeDropThreshold,
  };
}

/**
 * Per-register POS cockpit preferences (pinned favorites, catalog density,
 * cart handedness, audio cues, and drawer safe-drop cash threshold), backed
 * by `PosTerminalConfig` with instant local cache so the register never stalls.
 */
export function usePosTerminalPrefs(registerId: string) {
  const [prefs, setPrefs] = useState<PosTerminalPrefs>(() => readCached(registerId));
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setPrefs(readCached(registerId));
  }, [registerId]);

  const remote = useErpResource(
    registerId ? `pos:terminal-prefs:${registerId}` : null,
    (signal) => fetchPosTerminalConfig(registerId, signal),
  );

  useEffect(() => {
    if (!remote.data?.config) return;
    setPrefs((prev) => {
      const next = parseServerConfig(remote.data?.config, prev);
      writeCached(registerId, next);
      return next;
    });
  }, [remote.data, registerId]);

  const commit = useCallback(
    async (
      updater: (prev: PosTerminalPrefs) => PosTerminalPrefs,
      payload: Parameters<typeof savePosTerminalConfig>[1],
    ): Promise<boolean> => {
      let nextSnapshot = DEFAULT_PREFS;
      setPrefs((prev) => {
        nextSnapshot = updater(prev);
        writeCached(registerId, nextSnapshot);
        return nextSnapshot;
      });
      if (!registerId) return true;
      setSaving(true);
      try {
        await savePosTerminalConfig(registerId, payload);
        return true;
      } catch {
        // Keep local cache responsive even while offline or for restricted roles.
        return false;
      } finally {
        setSaving(false);
      }
    },
    [registerId],
  );

  const toggleFavorite = useCallback(
    (productId: string) => {
      const id = productId.trim();
      if (!id) return;
      const exists = prefs.favoriteProducts.includes(id);
      const nextFavs = exists
        ? prefs.favoriteProducts.filter((item) => item !== id)
        : [id, ...prefs.favoriteProducts].slice(0, 60);
      void commit(
        (prev) => ({ ...prev, favoriteProducts: nextFavs }),
        { favorite_products: nextFavs },
      );
    },
    [prefs.favoriteProducts, commit],
  );

  const setCatalogDensity = useCallback(
    (catalogDensity: CatalogDensity) => {
      void commit(
        (prev) => ({ ...prev, catalogDensity }),
        { display_settings: { catalog_density: catalogDensity } },
      );
    },
    [commit],
  );

  const setCartSide = useCallback(
    (cartSide: CartSide) => {
      void commit(
        (prev) => ({ ...prev, cartSide }),
        { display_settings: { cart_side: cartSide } },
      );
    },
    [commit],
  );

  const setSoundEnabled = useCallback(
    (soundEnabled: boolean) => {
      void commit(
        (prev) => ({ ...prev, soundEnabled }),
        { display_settings: { sound_enabled: soundEnabled } },
      );
    },
    [commit],
  );

  const setSafeDropThreshold = useCallback(
    (amount: number) => {
      const safe = Number.isFinite(amount) && amount >= 0 ? amount : 0;
      return commit(
        (prev) => ({ ...prev, safeDropThreshold: safe }),
        { payment_settings: { safe_drop_threshold: safe } },
      );
    },
    [commit],
  );

  return {
    prefs,
    saving,
    loading: remote.loading,
    toggleFavorite,
    setCatalogDensity,
    setCartSide,
    setSoundEnabled,
    setSafeDropThreshold,
  };
}
