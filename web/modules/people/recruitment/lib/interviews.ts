import { localIsoDay } from '@erp/kit/days';
import { formatDateTime } from '@erp/kit/format';

/**
 * Interview rooms: the figures the interviews screen shows, and the messages
 * the live room's socket carries (peers coming and going, canvas edits).
 */

interface RoomLike {
  readonly status: string;
  readonly jobApplicationId: string;
  readonly guestLinkEnabled: boolean;
  readonly guestLinkExpiresAt?: string;
}

/** A timestamp as a medium date and short time; a dash when missing or unreadable. */
export function stampLabel(value: string): string {
  return formatDateTime(value) || '—';
}

/** A guest link's state: off, on, or on until its expiry when the room has one. */
export function guestLinkLabel(enabled: boolean, expiresAt: string, now = Date.now()): string {
  if (!enabled) return 'Off';
  if (Date.parse(expiresAt) <= now) return 'Expired';
  const until = formatDateTime(expiresAt);
  return until ? `On until ${until}` : 'On';
}

/** The viewer's calendar day of a timestamp; empty when missing or unreadable. */
export function localDayOf(stamp: string): string {
  const date = stamp ? new Date(stamp) : null;
  return date && !Number.isNaN(date.getTime()) ? localIsoDay(date) : '';
}

export function isLiveSession(session: { readonly status: string }): boolean {
  return session.status === 'active';
}

export function guestLinkActive(session: RoomLike, now = Date.now()): boolean {
  return (
    isLiveSession(session) &&
    session.guestLinkEnabled &&
    !(Date.parse(session.guestLinkExpiresAt ?? '') <= now)
  );
}

export interface InterviewStats {
  readonly total: number;
  readonly live: number;
  readonly ended: number;
  readonly linked: number;
  /** Live rooms a candidate can join through their guest link. */
  readonly guestLinksOn: number;
}

export function interviewStats(sessions: readonly RoomLike[], now = Date.now()): InterviewStats {
  let live = 0;
  let linked = 0;
  let guestLinksOn = 0;
  for (const session of sessions) {
    const open = isLiveSession(session);
    if (open) live += 1;
    if (session.jobApplicationId) linked += 1;
    if (guestLinkActive(session, now)) guestLinksOn += 1;
  }
  return { total: sessions.length, live, ended: sessions.length - live, linked, guestLinksOn };
}

export interface RoomPeer {
  readonly id: string;
  readonly name: string;
}

export interface CanvasPatch {
  readonly code?: string;
  readonly language?: string;
  readonly prompt?: string;
}

const CANVAS_KEYS = [
  'code',
  'language',
  'prompt',
] as const satisfies readonly (keyof CanvasPatch)[];

export type RoomEvent =
  | { readonly type: 'peers'; readonly peers: readonly RoomPeer[] }
  | { readonly type: 'joined'; readonly peer: RoomPeer }
  | { readonly type: 'left'; readonly peerId: string }
  | { readonly type: 'canvas'; readonly patch: CanvasPatch };

function record(value: unknown): Record<string, unknown> | null {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null;
}

function peerOf(value: unknown): RoomPeer | null {
  const row = record(value);
  if (!row) return null;
  const id = String(row['id'] ?? '');
  return id ? { id, name: String(row['name'] ?? 'Participant') } : null;
}

/** One socket frame as a room event; null for frames the room ignores or cannot read. */
export function parseRoomMessage(data: unknown): RoomEvent | null {
  let msg: Record<string, unknown> | null;
  try {
    msg = record(JSON.parse(String(data)));
  } catch {
    return null;
  }
  if (!msg) return null;
  switch (msg['type']) {
    case 'room_state':
      return Array.isArray(msg['peers'])
        ? {
            type: 'peers',
            peers: msg['peers'].map(peerOf).filter((p): p is RoomPeer => p !== null),
          }
        : null;
    case 'peer_joined': {
      const peer = peerOf(msg['peer']);
      return peer ? { type: 'joined', peer } : null;
    }
    case 'peer_left':
      return { type: 'left', peerId: String(msg['peerId'] ?? '') };
    case 'op': {
      const op = record(msg['op']);
      if (!op) return null;
      const patch: { -readonly [K in keyof CanvasPatch]?: string } = {};
      for (const key of CANVAS_KEYS) {
        const value = op[key];
        if (typeof value === 'string') patch[key] = value;
      }
      return { type: 'canvas', patch };
    }
    default:
      return null;
  }
}

/** Who is in the room after `event`. */
export function peersAfter(peers: readonly RoomPeer[], event: RoomEvent): readonly RoomPeer[] {
  switch (event.type) {
    case 'peers':
      return event.peers;
    case 'joined':
      return peers.some((p) => p.id === event.peer.id) ? peers : [...peers, event.peer];
    case 'left':
      return peers.filter((p) => p.id !== event.peerId);
    default:
      return peers;
  }
}
