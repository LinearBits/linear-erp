import { useEffect, useState } from 'react';
import { Building2, Castle, Code2, DoorOpen, GraduationCap } from 'lucide-react';
import { pagePath } from '@/lib/navigation/appRoute';
import { createModuleStateStore } from '@/lib/persistence/moduleState';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { ErpHomePulse, ErpHomePulseCard } from './ErpHomePulse';
import { ERP_MODULES } from './moduleRegistry';

const bigOCityState = createModuleStateStore('erp-big-o-city', {
  localPrefix: 'lb.erp.big-o-city.',
});
const palacesState = createModuleStateStore('erp-palaces', {
  localPrefix: 'lb.erp.palaces.',
});

const PALACE_WORLD_IDS = [
  'algo-city',
  'system-citadel',
  'python-conservatory',
  'ai-observatory',
  'concurrency-foundry',
] as const;

function countUniqueStrings(value: unknown): number {
  if (!Array.isArray(value)) return 0;
  return new Set(value.filter((v): v is string => typeof v === 'string' && v.trim() !== '')).size;
}

function countRememberedPalaceScenes(): number {
  return PALACE_WORLD_IDS.reduce(
    (sum, id) => sum + countUniqueStrings(palacesState.getLocal<unknown>(`progress.${id}`, [])),
    0,
  );
}

function readBigOCityCounts(): { visited: number; bookmarks: number } {
  return {
    visited: countUniqueStrings(bigOCityState.getLocal<unknown>('visited', [])),
    bookmarks: countUniqueStrings(bigOCityState.getLocal<unknown>('bookmarks', [])),
  };
}

/**
 * Unified Learning & Memory continuity strip on the ERP home (`/` and `/erp`):
 * connects Coding Studio, Memory Palaces (2D walkable worlds), Big O City (3D
 * algorithm districts), and Memory House with live PostgreSQL-synced progress.
 */
export default function ErpHomeLearningTile() {
  const hasPalaces = ERP_MODULES.some((m) => m.id === 'palaces');
  const hasBigOCity = ERP_MODULES.some((m) => m.id === 'big-o-city');
  const [palaceScenes, setPalaceScenes] = useState<number>(countRememberedPalaceScenes);
  const [cityCounts, setCityCounts] = useState(readBigOCityCounts);

  useEffect(() => {
    const cleanups: Array<() => void> = [];
    if (hasPalaces) {
      for (const id of PALACE_WORLD_IDS) {
        cleanups.push(
          palacesState.hydrate<unknown>(`progress.${id}`, (remote) => {
            if (!Array.isArray(remote)) return;
            const local = palacesState.getLocal<unknown>(`progress.${id}`, []);
            const merged = [
              ...new Set([
                ...(Array.isArray(local) ? local : []),
                ...remote.filter((v): v is string => typeof v === 'string' && v.trim() !== ''),
              ]),
            ];
            palacesState.setLocal(`progress.${id}`, merged);
            setPalaceScenes(countRememberedPalaceScenes());
          }),
        );
      }
    }
    if (hasBigOCity) {
      cleanups.push(
        bigOCityState.hydrate<{
          readonly visited?: readonly string[];
          readonly bookmarks?: readonly string[];
        }>('state.v1', (remote) => {
          if (!remote || typeof remote !== 'object') return;
          if (Array.isArray(remote.visited)) {
            const local = bigOCityState.getLocal<unknown>('visited', []);
            bigOCityState.setLocal('visited', [
              ...new Set([
                ...(Array.isArray(local) ? local : []),
                ...remote.visited.filter((v): v is string => typeof v === 'string'),
              ]),
            ]);
          }
          if (Array.isArray(remote.bookmarks)) {
            const local = bigOCityState.getLocal<unknown>('bookmarks', []);
            bigOCityState.setLocal('bookmarks', [
              ...new Set([
                ...(Array.isArray(local) ? local : []),
                ...remote.bookmarks.filter((v): v is string => typeof v === 'string'),
              ]),
            ]);
          }
          setCityCounts(readBigOCityCounts());
        }),
      );
    }
    return () => {
      for (const stop of cleanups) stop();
    };
  }, [hasPalaces, hasBigOCity]);

  return (
    <ErpHomePulse
      id="erp-home-learning"
      title="Learning Pulse"
      category="Learning"
      icon={GraduationCap}
      href={pagePath('learn')}
      action="Open My Learning"
    >
      <ErpHomePulseCard
        icon={Code2}
        href={pagePath('workspace')}
        label="Coding Studio"
        value="Practice & Trace"
        hint="Live runner, visual traces & courses"
      />

      {hasPalaces && (
        <ErpHomePulseCard
          icon={Castle}
          href={erpModulePath('palaces')}
          label="Memory Palaces"
          value={palaceScenes > 0 ? `${formatCount(palaceScenes)} remembered` : '5 worlds'}
          hint="Walkable algorithm & CS memory palaces"
        />
      )}

      {hasBigOCity && (
        <ErpHomePulseCard
          icon={Building2}
          href={erpModulePath('big-o-city', 'rooms')}
          label="Big O City"
          value={
            cityCounts.visited > 0 ? `${formatCount(cityCounts.visited)} explored` : '16 districts'
          }
          hint={
            cityCounts.bookmarks > 0
              ? `${formatCount(cityCounts.bookmarks)} bookmarked rooms`
              : '3D algorithm city & room library'
          }
        />
      )}

      <ErpHomePulseCard
        icon={DoorOpen}
        href={pagePath('memory-rooms')}
        label="Memory House"
        value="Walk & Recall"
        hint="Diorama memory rooms & Scene Book"
      />
    </ErpHomePulse>
  );
}
