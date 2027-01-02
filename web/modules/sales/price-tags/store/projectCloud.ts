import {
  fetchAccountCloudValue,
  scheduleAccountCloudWrite,
  writeAccountCloudVersion,
  type AccountCloudWriteOutcome,
} from '@/lib/persistence/accountCloudStorage';
import { sameValue } from './projectStoreHelpers';
import { accountLocalKey, createModuleStateStore } from '@/lib/persistence/moduleState';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import { currentAccountSession } from '@/lib/session/accountSession';
import { readJson, writeJson } from '../lib/storage';
import type { ProjectDoc, ProjectSummary } from '../lib/types';

const EXTENSION = 'erp-price-tags';
const INDEX = 'projects.index.v1';
const PROJECT_READ_LIMIT = 4;
const cloud = createModuleStateStore(EXTENSION, { localPrefix: 'lb.erp.price-tags.' });

/**
 * The project list this browser means the account's cloud copy to hold.
 * A project joins it only once its document is stored there, so another
 * device is never pointed at a document it cannot fetch.
 */
const CLOUD_INDEX_KEY = 'lb.erp.price-tags.cloud-projects:v1';
/** That list as the cloud last confirmed it, so the same list is not sent twice. */
const CLOUD_SENT_KEY = 'lb.erp.price-tags.cloud-projects-sent:v1';
/** Projects saved here whose upload was not seen to finish; the next visit sends them. */
const PENDING_KEY = 'lb.erp.price-tags.cloud-pending:v1';

/**
 * The host gives a session 120 writes a minute for everything it does, two
 * back each second. A project stored in n parts costs 2n + 2 of them (new
 * parts, manifest, old parts, list), so the first upload after a pause waits
 * only for the burst of edits to end, and the next keeps far enough behind
 * it to spend a quarter of what comes back.
 */
const QUIET_MS = 2_000;
const MIN_SPACING_MS = 10_000;
const SPACING_PER_WRITE_MS = 2_000;
/** Leaving the page sends at once, though no faster than writes come back. */
const REFILL_PER_WRITE_MS = 500;
const RETRY_MS = [15_000, 60_000, 240_000];
const WHOLE_CHARS = 30 * 1024;
const PART_CHARS = 28 * 1024;

export function summaryOf(doc: ProjectDoc): ProjectSummary {
  return {
    id: doc.meta.id,
    name: doc.meta.name,
    updatedAt: doc.meta.updatedAt,
    labelCount: doc.nodes.length,
    productCount: doc.productOrder.length,
  };
}

function writesFor(doc: ProjectDoc): number {
  const chars = JSON.stringify(doc).length;
  return chars <= WHOLE_CHARS ? 2 : 2 * Math.ceil(chars / PART_CHARS) + 2;
}

function asIndex(raw: unknown): ProjectSummary[] | null {
  return Array.isArray(raw)
    ? (raw as ProjectSummary[]).filter((entry) => typeof entry?.id === 'string')
    : null;
}

/** Null until this browser has recorded a list for the account. */
function knownCloudIndex(accountId: string): ProjectSummary[] | null {
  return readJson(accountLocalKey(CLOUD_INDEX_KEY, accountId), asIndex);
}

function rememberCloudIndex(accountId: string, entries: ProjectSummary[]): void {
  writeJson(accountLocalKey(CLOUD_INDEX_KEY, accountId), entries);
}

/**
 * The cloud's list as known here. Before this browser kept one, every saved
 * project was listed there, so `listedHere` stands in for it the first time.
 */
function cloudIndex(accountId: string, listedHere: ProjectSummary[]): ProjectSummary[] {
  const known = knownCloudIndex(accountId);
  if (known) return known;
  rememberCloudIndex(accountId, listedHere);
  return listedHere;
}

/** `ours` with what other devices listed since `sent`, the list last seen in the cloud. */
function withListedElsewhere(
  ours: ProjectSummary[],
  sent: ProjectSummary[],
  remote: ProjectSummary[],
): ProjectSummary[] {
  const find = (list: ProjectSummary[], id: string) => list.find((entry) => entry.id === id);
  const merged = ours.map((entry) =>
    find(sent, entry.id)?.updatedAt === entry.updatedAt ? (find(remote, entry.id) ?? entry) : entry,
  );
  // One the cloud had when last seen, and gone from here, was deleted here.
  const added = remote.filter(({ id }) => !find(ours, id) && !find(sent, id));
  return [...merged, ...added];
}

async function addListedElsewhere(
  accountId: string,
  ours: ProjectSummary[],
  sent: string | null,
): Promise<void> {
  const remote = asIndex(await cloud.readCloud<unknown>(INDEX));
  if (!remote || currentAccountSession().accountId !== accountId) return;
  const list = JSON.stringify(ours);
  // A list published since does this for itself.
  if (JSON.stringify(knownCloudIndex(accountId)) !== list) return;
  const seen = asIndex(JSON.parse(sent ?? '[]')) ?? [];
  const merged = withListedElsewhere(ours, seen, remote);
  if (JSON.stringify(merged) !== list) publishCloudIndex(accountId, merged);
}

function publishCloudIndex(accountId: string, entries: ProjectSummary[], attempt = 0): void {
  rememberCloudIndex(accountId, entries);
  const sentKey = accountLocalKey(CLOUD_SENT_KEY, accountId);
  const list = JSON.stringify(entries);
  const sent = readJson(sentKey, (raw) => (typeof raw === 'string' ? raw : null));
  if (sent === list) return;
  const wait = attempt === 0 ? undefined : RETRY_MS[attempt - 1];
  scheduleAccountCloudWrite(EXTENSION, INDEX, entries, wait, (stored) => {
    if (stored) writeJson(sentKey, list);
    // A list published since goes up by itself; only the one still meant is sent again.
    const meant = JSON.stringify(knownCloudIndex(accountId)) === list;
    if (!stored && meant && RETRY_MS[attempt] !== undefined) {
      publishCloudIndex(accountId, entries, attempt + 1);
    }
  });
  void addListedElsewhere(accountId, entries, sent).catch(() => undefined);
}

function idList(key: string, accountId: string): string[] {
  return readJson(accountLocalKey(key, accountId), (raw) =>
    Array.isArray(raw) ? raw.filter((id): id is string => typeof id === 'string') : [],
  );
}

function setPending(accountId: string, id: string, pending: boolean): void {
  const ids = idList(PENDING_KEY, accountId);
  if (ids.includes(id) === pending) return;
  const next = pending ? [...ids, id] : ids.filter((held) => held !== id);
  writeJson(accountLocalKey(PENDING_KEY, accountId), next);
}

export type LocalOnlyReason = 'too-large' | 'full' | 'conflict' | 'unavailable';

interface Upload {
  base: ProjectDoc | null;
  /** The latest saved copy. */
  doc: ProjectDoc;
  /** Whether the project is still on this browser's list. */
  listed: () => boolean;
  /** When the upload now scheduled starts; in the past once it has. */
  dueAt: number;
  /** When the one before it started. */
  startedAt: number;
  /** What an upload of the project costs the host's allowance. */
  writes: number;
  retries: number;
  timer?: ReturnType<typeof setTimeout> | undefined;
  superseded?: boolean;
}

interface ProjectCloudState {
  host?: CloudProjectHost | undefined;
  readonly localOnly: Map<string, LocalOnlyReason | 'dismissed'>;
  readonly localOnlyListeners: Set<() => void>;
  readonly uploads: Map<string, Upload>;
  readonly fetching: Map<string, symbol>;
  readonly lastOpened: Map<string, string>;
}

const PROJECT_CLOUD_TOKEN = createRuntimeToken<ProjectCloudState>('erp:price-tags:project-cloud');

function getCloudState(runtime: AppRuntime): ProjectCloudState {
  return runtime.get(PROJECT_CLOUD_TOKEN, (rt) => {
    const state: ProjectCloudState = {
      localOnly: new Map(),
      localOnlyListeners: new Set(),
      uploads: new Map(),
      fetching: new Map(),
      lastOpened: new Map(),
    };
    rt.onAccountReset(() => {
      const hadNotice = state.localOnly.size > 0;
      state.localOnly.clear();
      for (const upload of state.uploads.values()) clearTimeout(upload.timer);
      state.uploads.clear();
      state.fetching.clear();
      state.lastOpened.clear();
      if (hadNotice) {
        for (const listener of state.localOnlyListeners) listener();
      }
    });
    return state;
  });
}

function noteLocalOnly(
  id: string,
  reason: LocalOnlyReason | null,
  state: ProjectCloudState | null,
): void {
  if (!state) return;
  // One notice a project: a dismissed one stays so until the project syncs again.
  if (state.localOnly.has(id) === (reason !== null)) return;
  if (reason === null) state.localOnly.delete(id);
  else state.localOnly.set(id, reason);
  for (const listener of state.localOnlyListeners) listener();
}

/** Why a project stays on this device only, until the user dismisses the notice. */
export function localOnlyReason(
  id: string,
  runtime: AppRuntime = currentAppRuntime(),
): LocalOnlyReason | null {
  const reason = getCloudState(runtime).localOnly.get(id);
  return reason === undefined || reason === 'dismissed' ? null : reason;
}

export function dismissLocalOnly(id: string, runtime: AppRuntime = currentAppRuntime()): void {
  if (localOnlyReason(id, runtime) === null) return;
  const state = getCloudState(runtime);
  state.localOnly.set(id, 'dismissed');
  for (const listener of state.localOnlyListeners) listener();
}

export function subscribeLocalOnly(
  listener: () => void,
  runtime: AppRuntime = currentAppRuntime(),
): () => void {
  const { localOnlyListeners } = getCloudState(runtime);
  localOnlyListeners.add(listener);
  return () => {
    localOnlyListeners.delete(listener);
  };
}

function send(accountId: string, upload: Upload, state: ProjectCloudState | null): void {
  const { doc } = upload;
  const key = `${accountId}:${doc.meta.id}`;
  clearTimeout(upload.timer);
  if (state?.fetching.has(key)) return;
  upload.timer = setTimeout(
    () => {
      upload.timer = undefined;
      if (currentAccountSession().accountId !== accountId || state?.fetching.has(key)) return;
      void sendVersion(accountId, upload, doc, state);
    },
    Math.max(0, upload.dueAt - Date.now()),
  );
}

async function sendVersion(
  accountId: string,
  upload: Upload,
  doc: ProjectDoc,
  state: ProjectCloudState | null,
): Promise<void> {
  const { id } = doc.meta;
  const key = `project.${id}`;
  const current = () =>
    currentAccountSession().accountId === accountId && !upload.superseded && upload.listed();
  const read = await fetchAccountCloudValue<ProjectDoc>(EXTENSION, key);
  if (!current() || upload.doc !== doc) return;
  if (!read.answered) {
    settle(accountId, upload, doc, 'failed', state);
    return;
  }
  if (!read.version) {
    noteLocalOnly(id, 'unavailable', state);
    return;
  }
  const remote = state?.host?.normalizeDoc(read.value);
  if (sameValue(read.value, doc) || (remote && sameValue(remote, state?.host?.normalizeDoc(doc)))) {
    settle(accountId, upload, doc, 'stored', state);
    return;
  }
  const matchesBase = upload.base !== null && sameValue(remote ?? read.value, upload.base);
  const newToCloud =
    read.value === null && !knownCloudIndex(accountId)?.some((entry) => entry.id === id);
  let outcome: AccountCloudWriteOutcome =
    (read.value === null && upload.base === null) || newToCloud || matchesBase
      ? await writeAccountCloudVersion(EXTENSION, key, doc, read.version)
      : 'conflict';
  if (outcome === 'conflict' && current() && state?.host) {
    const fresh = await fetchAccountCloudValue<ProjectDoc>(EXTENSION, key);
    if (!current()) return;
    if (!fresh.answered) outcome = 'failed';
    else if (sameValue(fresh.value, doc)) outcome = 'stored';
    else {
      const latest = state.host.normalizeDoc(fresh.value);
      if (latest?.meta.id === id && state.host.adopt(latest, accountId, true, true)) {
        clearTimeout(upload.timer);
        upload.superseded = true;
        state.uploads.delete(`${accountId}:${id}`);
        setPending(accountId, id, false);
        noteLocalOnly(id, null, state);
        const listed = state.host.listProjects(accountId).filter((entry) => entry.id !== id);
        state.host.writeIndex([summaryOf(latest), ...listed], accountId);
        const others = cloudIndex(accountId, []).filter((entry) => entry.id !== id);
        rememberCloudIndex(accountId, [summaryOf(latest), ...others]);
        return;
      }
    }
  }
  settle(accountId, upload, doc, outcome, state);
}

function queueUpload(
  accountId: string,
  doc: ProjectDoc,
  listed: () => boolean,
  state: ProjectCloudState | null,
  base: ProjectDoc | null = null,
): void {
  const key = `${accountId}:${doc.meta.id}`;
  const upload: Upload = state?.uploads.get(key) ?? {
    doc,
    base,
    listed,
    dueAt: 0,
    startedAt: 0,
    writes: writesFor(doc),
    retries: 0,
  };
  state?.uploads.set(key, upload);
  Object.assign(upload, { doc, listed, retries: 0 });
  const now = Date.now();
  if (upload.dueAt <= now) {
    const spacing = Math.max(MIN_SPACING_MS, upload.writes * SPACING_PER_WRITE_MS);
    upload.startedAt = upload.dueAt;
    upload.dueAt = Math.max(
      now + QUIET_MS,
      upload.startedAt === 0 ? 0 : upload.startedAt + spacing,
    );
  }
  setPending(accountId, doc.meta.id, true);
  send(accountId, upload, state);
}

function settle(
  accountId: string,
  upload: Upload,
  doc: ProjectDoc,
  outcome: AccountCloudWriteOutcome,
  state: ProjectCloudState | null,
): void {
  const { id } = doc.meta;
  if (currentAccountSession().accountId !== accountId || upload.superseded) return;
  if (!upload.listed()) {
    // Deleted here while it was on its way up, so what landed comes down again.
    if (outcome === 'stored') eraseCloudProjectWithState(id, state);
    return;
  }
  const latest = upload.doc === doc;
  if (outcome === 'failed') {
    const wait = RETRY_MS[upload.retries];
    if (!latest || wait === undefined) return;
    upload.retries += 1;
    upload.startedAt = upload.dueAt;
    upload.dueAt = Date.now() + wait;
    send(accountId, upload, state);
    return;
  }
  if (latest) noteLocalOnly(id, outcome === 'stored' ? null : outcome, state);
  // A project too large to send cost nothing, so its next save need not wait long.
  upload.writes = outcome === 'too-large' ? 0 : writesFor(doc);
  if (outcome !== 'stored') return;
  upload.base = state?.host?.normalizeDoc(doc) ?? doc;
  if (latest) setPending(accountId, id, false);
  const others = cloudIndex(accountId, []).filter((entry) => entry.id !== id);
  publishCloudIndex(accountId, [summaryOf(doc), ...others]);
}

/**
 * Uploads a saved project. `listedBefore` is this browser's project list
 * from before the save; `listed` says whether the project is still on it.
 */
export function uploadProject(
  doc: ProjectDoc,
  listedBefore: ProjectSummary[],
  listed: () => boolean,
  runtime: AppRuntime = currentAppRuntime(),
  base: ProjectDoc | null = null,
): void {
  const { accountId } = currentAccountSession();
  if (!accountId) return;
  const state = getCloudState(runtime);
  cloudIndex(accountId, listedBefore);
  queueUpload(accountId, doc, listed, state, base);
  if (state && state.lastOpened.get(accountId) === doc.meta.id) return;
  state?.lastOpened.set(accountId, doc.meta.id);
  cloud.scheduleWrite('last-project.v1', doc.meta.id);
}

/** Sends what is waiting as the page is left. */
export function flushCloudUploads(runtime: AppRuntime = currentAppRuntime()): void {
  const state = getCloudState(runtime);
  const { accountId } = currentAccountSession();
  const now = Date.now();
  for (const [key, upload] of state.uploads) {
    if (!accountId || !key.startsWith(`${accountId}:`) || upload.dueAt <= now) continue;
    upload.dueAt = Math.max(now, upload.startedAt + upload.writes * REFILL_PER_WRITE_MS);
    send(accountId, upload, state);
  }
}

/** Takes a project off the cloud's list and leaves its document there. */
export function unlistCloudProject(id: string, listedBefore: ProjectSummary[]): void {
  const { accountId } = currentAccountSession();
  if (!accountId) return;
  const listed = cloudIndex(accountId, listedBefore);
  publishCloudIndex(
    accountId,
    listed.filter((entry) => entry.id !== id),
  );
}

function eraseCloudProjectWithState(id: string, state: ProjectCloudState | null): void {
  const { accountId } = currentAccountSession();
  if (accountId) {
    const key = `${accountId}:${id}`;
    clearTimeout(state?.uploads.get(key)?.timer);
    state?.uploads.delete(key);
    setPending(accountId, id, false);
  }
  noteLocalOnly(id, null, state);
  void cloud.deleteCloud(`project.${id}`);
}

/** Deletes a project's document from the cloud, with any upload of it still waiting. */
export function eraseCloudProject(id: string, runtime: AppRuntime = currentAppRuntime()): void {
  eraseCloudProjectWithState(id, getCloudState(runtime));
}

export interface CloudProjectHost {
  normalizeIndex(raw: unknown): ProjectSummary[];
  normalizeDoc(raw: unknown): ProjectDoc | null;
  listProjects(accountId: string): ProjectSummary[];
  /** The account's stored copy of a project, or null without a readable one. */
  load(id: string, accountId: string): ProjectDoc | null;
  /** The `updatedAt` of the account's stored copy of a project, or null without one. */
  storedAt(id: string, accountId: string): string | null;
  /** Stores a fetched project for the account. False when storage refused it. */
  adopt(doc: ProjectDoc, accountId: string, pending: boolean, divergent?: boolean): boolean;
  writeIndex(entries: ProjectSummary[], accountId: string): void;
}

/** Sends the projects a visit ended before uploading, unless the cloud's copy is the newer. */
function resumeUploads(
  host: CloudProjectHost,
  accountId: string,
  remoteIndex: ProjectSummary[],
  listedAtStart: ReadonlyMap<string, ProjectSummary>,
  state: ProjectCloudState | null,
): void {
  const pending = idList(PENDING_KEY, accountId);
  if (!pending.length) return;
  const byId = new Map(remoteIndex.map((entry) => [entry.id, entry]));
  for (const id of pending) {
    const doc = listedAtStart.has(id) ? host.load(id, accountId) : null;
    const remote = byId.get(id);
    if (!doc) {
      setPending(accountId, id, false);
    } else if (!remote || remote.updatedAt <= doc.meta.updatedAt) {
      queueUpload(
        accountId,
        doc,
        () => host.listProjects(accountId).some((entry) => entry.id === id),
        state,
      );
    }
  }
}

/**
 * Brings the account's projects from other devices into this browser, once
 * per sign-in. Returns the function that stops it.
 */
export function hydrateCloudProjects(
  host: CloudProjectHost,
  runtime: AppRuntime = currentAppRuntime(),
): () => void {
  const state = getCloudState(runtime);
  state.host = host;
  const stop = cloud.hydrate<unknown>(INDEX, (remote, accountId) => {
    const remoteIndex = host.normalizeIndex(remote);
    rememberCloudIndex(accountId, remoteIndex);
    writeJson(accountLocalKey(CLOUD_SENT_KEY, accountId), JSON.stringify(remoteIndex));
    const stillSignedIn = () => currentAccountSession().accountId === accountId;
    const listedAtStart = new Map(host.listProjects(accountId).map((entry) => [entry.id, entry]));
    resumeUploads(host, accountId, remoteIndex, listedAtStart, state);
    const toFetch = remoteIndex.filter((entry) => {
      const local = listedAtStart.get(entry.id);
      const newer = !local || entry.updatedAt > local.updatedAt;
      return newer || host.storedAt(entry.id, accountId) === null;
    });
    if (toFetch.length === 0) return;
    // Pause uploads for queued projects too, until the newer cloud copy has been checked.
    const run = Symbol();
    for (const entry of toFetch) {
      const key = `${accountId}:${entry.id}`;
      state.fetching.set(key, run);
      clearTimeout(state.uploads.get(key)?.timer);
    }
    const fetchProject = async (entry: ProjectSummary) => {
      const key = `${accountId}:${entry.id}`;
      const current = () =>
        state.fetching.get(key) === run && state.host === host && stillSignedIn();
      let doc: ProjectDoc | null;
      try {
        if (!current()) return null;
        const value = await cloud.readCloud<unknown>(`project.${entry.id}`);
        if (!current()) return null;
        doc = host.normalizeDoc(value);
      } catch {
        return null;
      } finally {
        if (state.fetching.get(key) === run) state.fetching.delete(key);
      }
      if (!doc || doc.meta.id !== entry.id) return null;
      // Deleted here while the fetch was under way: it stays deleted.
      if (
        listedAtStart.has(entry.id) &&
        !host.listProjects(accountId).some((listed) => listed.id === entry.id)
      )
        return null;
      // The cloud's list can be ahead of its document, so a newer copy held here is kept.
      const held = host.storedAt(entry.id, accountId);
      if (held !== null && doc.meta.updatedAt <= held) {
        const waiting = state.uploads.get(key);
        if (waiting && idList(PENDING_KEY, accountId).includes(entry.id)) {
          send(accountId, waiting, state);
        }
        return null;
      }
      const pending = idList(PENDING_KEY, accountId).includes(entry.id);
      if (!host.adopt(doc, accountId, pending)) return null;
      const waiting = state.uploads.get(key);
      if (waiting) {
        clearTimeout(waiting.timer);
        waiting.superseded = true;
        state.uploads.delete(key);
      }
      if (pending) setPending(accountId, entry.id, false);
      return summaryOf(doc);
    };
    const fetched: (ProjectSummary | null)[] = [];
    const entries = toFetch.entries();
    const worker = async () => {
      for (const [i, entry] of entries) fetched[i] = await fetchProject(entry);
    };
    const size = Math.min(PROJECT_READ_LIMIT, toFetch.length);
    void Promise.all(Array.from({ length: size }, worker)).then(() => {
      if (!stillSignedIn()) return;
      // A project deleted here since its copy arrived is not listed again.
      const adopted = fetched.filter(
        (summary): summary is ProjectSummary =>
          summary !== null && host.storedAt(summary.id, accountId) === summary.updatedAt,
      );
      if (adopted.length === 0) return;
      const ids = new Set(adopted.map((summary) => summary.id));
      // Read again: a project saved or deleted here during the fetches keeps its place.
      const kept = host.listProjects(accountId).filter((entry) => !ids.has(entry.id));
      host.writeIndex([...adopted, ...kept], accountId);
    });
  });
  return () => {
    if (state.host === host) state.host = undefined;
    stop();
  };
}
