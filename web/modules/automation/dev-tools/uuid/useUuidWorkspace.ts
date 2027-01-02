import { useCallback, useEffect, useMemo, useRef, useState, type SetStateAction } from 'react';
import { CODE_LANGUAGES, type CodeLanguage } from '../shared/code-languages';
import { readStoredJson } from '../shared/storage';
import { useCopied } from '../shared/useCopied';
import {
  createUuidGenerator,
  inspectUuid,
  NAMESPACES,
  parseUuid,
  uuidFormats,
  VERSION_SUMMARY,
  VERSIONS,
  variantLabel,
  type UuidVersion,
} from './uuid-core';
import { formatTimestamp } from './uuid-snippets';
import { makeId, sanitizeHistory, uuidKey, type HistoryEntry } from './sidebar-tools';
import { useBulkMint } from './useBulkMint';

export type NamespaceChoice = 'dns' | 'url' | 'oid' | 'x500' | 'custom';

// Fixed v4 so the server render and the client's first render agree; a fresh
// identifier is minted right after hydration.
const INITIAL_UUID = 'b3b1c1c0-5e6f-4a2d-9c3e-7f8a9b0c1d2e';

const namespaceFor = (choice: NamespaceChoice, custom: string) =>
  choice === 'custom'
    ? custom
    : (NAMESPACES.find((entry) => entry.id === choice)?.uuid ?? NAMESPACES[0].uuid);

/**
 * The UUID board's state: the identifier on the board, the chosen version and
 * namespace, recents and mint history, the paste box, the bulk batch, and the
 * stored preferences and shared link that seed them.
 */
export function useUuidWorkspace() {
  const [generator] = useState(() => createUuidGenerator());
  const [current, setCurrent] = useState(INITIAL_UUID);
  const [version, setVersion] = useState<UuidVersion>('v4');
  const [nsChoice, setNsChoice] = useState<NamespaceChoice>('dns');
  const [customNs, setCustomNs] = useState('');
  const [nsName, setNsName] = useState('example.com');
  const [language, setLanguage] = useState<CodeLanguage>('JavaScript');
  const { copied, copy } = useCopied();
  const [mounted, setMounted] = useState(false);
  const [recents, setRecents] = useState<string[]>([]);
  const [history, setHistory] = useState<HistoryEntry[]>([]);
  const [pasteText, setPasteText] = useState('');
  const [pasteError, setPasteError] = useState(false);
  const [hydrated, setHydrated] = useState(false);
  const prefsDirty = useRef(false);

  const activeNamespace = namespaceFor(nsChoice, customNs);
  const namespaceValid = nsChoice !== 'custom' || parseUuid(customNs) !== null;

  const writeHistory = useCallback((next: HistoryEntry[]) => {
    try {
      window.localStorage.setItem(uuidKey('uuid-history'), JSON.stringify(next));
    } catch {
      // Non-fatal.
    }
  }, []);

  const recordRecent = useCallback((value: string) => {
    setRecents((previous) => {
      const next = [value, ...previous.filter((entry) => entry !== value)].slice(0, 8);
      try {
        window.localStorage.setItem(uuidKey('uuid-recents'), JSON.stringify(next));
      } catch {
        // Non-fatal.
      }
      return next;
    });
  }, []);

  const recordHistory = useCallback(
    (uuid: string, versionText: string) => {
      setHistory((previous) => {
        const next = [
          { id: makeId(), uuid, version: versionText, at: Date.now() },
          ...previous,
        ].slice(0, 100);
        writeHistory(next);
        return next;
      });
    },
    [writeHistory],
  );

  const clearHistory = useCallback(() => {
    setHistory([]);
    writeHistory([]);
  }, [writeHistory]);

  const mint = useCallback(
    (nextVersion: UuidVersion = version) => {
      const minted = generator.mintUuid(nextVersion, { namespace: activeNamespace, name: nsName });
      if (!minted) return;
      setCurrent(minted);
      recordRecent(minted);
      recordHistory(minted, nextVersion);
    },
    [generator, version, activeNamespace, nsName, recordRecent, recordHistory],
  );

  const chooseVersion = useCallback(
    (nextVersion: UuidVersion) => {
      prefsDirty.current = true;
      setVersion(nextVersion);
      const minted = generator.mintUuid(nextVersion, { namespace: activeNamespace, name: nsName });
      if (minted) {
        setCurrent(minted);
        if (nextVersion !== 'nil' && nextVersion !== 'max') {
          recordRecent(minted);
          recordHistory(minted, nextVersion);
        }
      }
    },
    [generator, activeNamespace, nsName, recordRecent, recordHistory],
  );

  const cycleVersion = useCallback(
    (step: number) => {
      const index = VERSIONS.indexOf(version);
      const next = VERSIONS[(index + step + VERSIONS.length) % VERSIONS.length];
      if (next) chooseVersion(next);
    },
    [version, chooseVersion],
  );

  const selectLanguage = useCallback((next: SetStateAction<CodeLanguage>) => {
    prefsDirty.current = true;
    setLanguage(next);
  }, []);
  // identifier immediately. Driven from the input handlers rather than an
  // effect on [version, namespace, name]: an effect would also re-fire after a
  // paste or a pin restore and silently overwrite the identifier the user just
  // asked to inspect. History stays out of it — keystrokes aren't mints.
  const rederive = useCallback(
    (namespace: string, name: string) => {
      if (version !== 'v3' && version !== 'v5') return;
      const derived = generator.mintUuid(version, { namespace, name });
      if (derived) setCurrent(derived);
    },
    [generator, version],
  );

  const changeNsChoice = useCallback(
    (choice: NamespaceChoice) => {
      setNsChoice(choice);
      rederive(namespaceFor(choice, customNs), nsName);
    },
    [rederive, customNs, nsName],
  );

  const changeCustomNs = useCallback(
    (value: string) => {
      setCustomNs(value);
      rederive(value, nsName);
    },
    [rederive, nsName],
  );

  const changeNsName = useCallback(
    (value: string) => {
      setNsName(value);
      rederive(activeNamespace, value);
    },
    [rederive, activeNamespace],
  );

  useEffect(() => {
    const loadStoredState = () => {
      setMounted(true);
      let storedVersion: UuidVersion = 'v4';
      const stored = readStoredJson(uuidKey('uuid-prefs'));
      if (stored && typeof stored === 'object' && !Array.isArray(stored)) {
        const { version: v, language: l } = stored as {
          version?: UuidVersion;
          language?: CodeLanguage;
        };
        if (v && VERSIONS.includes(v)) {
          storedVersion = v;
          setVersion(v);
        }
        if (l && CODE_LANGUAGES.includes(l)) setLanguage(l);
      }
      const recents = readStoredJson(uuidKey('uuid-recents'));
      if (Array.isArray(recents)) {
        setRecents(
          recents
            .filter(
              (entry): entry is string => typeof entry === 'string' && parseUuid(entry) !== null,
            )
            .slice(0, 8),
        );
      }
      const history = readStoredJson(uuidKey('uuid-history'));
      if (history !== null) setHistory(sanitizeHistory(history));

      // A shared link wins over the fresh mint; either way the placeholder
      // SSR identifier is replaced right after hydration.
      const sharedBytes = parseUuid(new URLSearchParams(window.location.search).get('u') ?? '');
      if (sharedBytes) {
        const shared = inspectUuid(sharedBytes).canonical;
        setCurrent(shared);
      } else {
        const minted = generator.mintUuid(storedVersion, {
          namespace: NAMESPACES[0].uuid,
          name: 'example.com',
        });
        if (minted) setCurrent(minted);
      }
      // State, not a ref: the save effect must skip until the loaded values
      // have actually committed, or it would overwrite storage with defaults.
      setHydrated(true);
    };
    loadStoredState();
  }, [generator]);

  useEffect(() => {
    if (!hydrated || !prefsDirty.current) return;
    try {
      window.localStorage.setItem(uuidKey('uuid-prefs'), JSON.stringify({ version, language }));
    } catch {
      // Storage full or blocked; preferences just won't persist.
    }
  }, [hydrated, version, language]);

  // History, recents, and prefs can sync from cloud hydration or another tab.
  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.storageArea !== window.localStorage) return;
      if (event.key === uuidKey('uuid-history')) {
        try {
          setHistory(event.newValue ? sanitizeHistory(JSON.parse(event.newValue)) : []);
        } catch {
          // Ignore malformed writes from elsewhere.
        }
      } else if (event.key === uuidKey('uuid-prefs')) {
        prefsDirty.current = false;
        const stored = readStoredJson(uuidKey('uuid-prefs'));
        if (stored && typeof stored === 'object' && !Array.isArray(stored)) {
          const { version: v, language: l } = stored as {
            version?: UuidVersion;
            language?: CodeLanguage;
          };
          if (v && VERSIONS.includes(v)) setVersion(v);
          if (l && CODE_LANGUAGES.includes(l)) setLanguage(l);
        }
      } else if (event.key === uuidKey('uuid-recents')) {
        const stored = readStoredJson(uuidKey('uuid-recents'));
        if (Array.isArray(stored)) {
          setRecents(
            stored
              .filter(
                (entry): entry is string => typeof entry === 'string' && parseUuid(entry) !== null,
              )
              .slice(0, 8),
          );
        }
      }
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, []);

  const shareUuid = useCallback(() => {
    const url = `${window.location.origin}${window.location.pathname}?u=${current}`;
    copy(url, 'share');
  }, [current, copy]);

  const changePasteText = useCallback((value: string) => {
    setPasteText(value);
    setPasteError(false);
  }, []);

  const applyPaste = useCallback(() => {
    const bytes = parseUuid(pasteText);
    if (!bytes) {
      setPasteError(true);
      return;
    }
    const info = inspectUuid(bytes);
    setCurrent(info.canonical);
    recordRecent(info.canonical);
    recordHistory(info.canonical, 'pasted');
    setPasteText('');
    setPasteError(false);
  }, [pasteText, recordRecent, recordHistory]);

  const adoptUuid = useCallback((value: string) => {
    const bytes = parseUuid(value);
    if (!bytes) return;
    setCurrent(inspectUuid(bytes).canonical);
  }, []);

  const bulk = useBulkMint(version, mounted);

  const currentBytes = useMemo(() => parseUuid(current) ?? new Uint8Array(16), [current]);
  const info = useMemo(() => inspectUuid(currentBytes), [currentBytes]);
  const formats = useMemo(() => uuidFormats(currentBytes), [currentBytes]);

  const copySummary = useCallback(() => {
    const lines = [
      `uuidForge — ${current}`,
      `${info.versionLabel} (${VERSION_SUMMARY[`v${info.version}` as UuidVersion] ?? 'fixed layout'}) · variant ${variantLabel(info.variant)}`,
      ...(info.timestampMs !== null ? [`Encoded time: ${formatTimestamp(info.timestampMs)}`] : []),
      '',
      ...formats.slice(0, 10).map((entry) => `${entry.label}: ${entry.value}`),
    ];
    copy(lines.join('\n'), 'summary');
  }, [current, info, formats, copy]);

  return {
    current,
    currentBytes,
    info,
    formats,
    version,
    mint,
    chooseVersion,
    cycleVersion,
    nsChoice,
    customNs,
    nsName,
    namespaceValid,
    changeNsChoice,
    changeCustomNs,
    changeNsName,
    language,
    setLanguage: selectLanguage,
    copied,
    copy,
    mounted,
    recents,
    history,
    clearHistory,
    pasteText,
    pasteError,
    changePasteText,
    applyPaste,
    adoptUuid,
    shareUuid,
    copySummary,
    bulk,
  };
}

export type UuidWorkspaceState = ReturnType<typeof useUuidWorkspace>;
