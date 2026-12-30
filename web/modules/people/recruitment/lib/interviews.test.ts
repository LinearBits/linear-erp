import { describe, expect, it } from 'vitest';
import {
  guestLinkLabel,
  interviewStats,
  isLiveSession,
  localDayOf,
  parseRoomMessage,
  peersAfter,
  stampLabel,
  type RoomPeer,
} from './interviews';
import {
  applicationLink,
  errorText,
  guestInviteUrl,
  interviewRoomLink,
  newRecordLink,
  pageParam,
} from './links';

const room = (status: string, jobApplicationId = '', guestLinkEnabled = false) => ({
  status,
  jobApplicationId,
  guestLinkEnabled,
});

describe('interview rooms', () => {
  it('counts live, ended, linked rooms and open guest links on live rooms only', () => {
    expect(isLiveSession({ status: 'active' })).toBe(true);
    expect(isLiveSession({ status: 'ended' })).toBe(false);
    expect(
      interviewStats([room('active', 'a1', true), room('active'), room('ended', 'a2', true)]),
    ).toEqual({ total: 3, live: 2, ended: 1, linked: 2, guestLinksOn: 1 });
  });

  it('labels a missing or unreadable timestamp with a dash', () => {
    expect(stampLabel('')).toBe('—');
    expect(stampLabel('not a date')).toBe('—');
    expect(stampLabel('2026-11-30T10:00:00Z')).not.toBe('—');
  });

  it('words the guest link without a dash when it has no expiry', () => {
    expect(guestLinkLabel(false, '2026-11-30T10:00:00Z')).toBe('Off');
    expect(guestLinkLabel(true, '')).toBe('On');
    expect(guestLinkLabel(true, 'not a date')).toBe('On');
    expect(guestLinkLabel(true, '2026-11-30T10:00:00Z', 0)).toBe(
      `On until ${stampLabel('2026-11-30T10:00:00Z')}`,
    );
  });

  it('excludes expired links even when the room is live and the link remains enabled', () => {
    const guestLinkExpiresAt = '2026-11-30T10:00:00Z';
    const now = Date.parse(guestLinkExpiresAt);
    expect(guestLinkLabel(true, guestLinkExpiresAt, now)).toBe('Expired');
    expect(
      interviewStats([{ ...room('active', 'a1', true), guestLinkExpiresAt }], now).guestLinksOn,
    ).toBe(0);
  });

  it('reads the viewer’s calendar day of a timestamp, not its UTC day', () => {
    expect(localDayOf('')).toBe('');
    expect(localDayOf('not a date')).toBe('');
    expect(localDayOf('2026-11-30T23:30:00')).toBe('2026-11-30');
    const late = new Date(2026, 10, 30, 23, 30);
    expect(localDayOf(late.toISOString())).toBe('2026-11-30');
  });

  it('reads room frames and ignores what it cannot use', () => {
    expect(parseRoomMessage('{bad json')).toBeNull();
    expect(parseRoomMessage('[]')).toBeNull();
    expect(parseRoomMessage(JSON.stringify({ type: 'cursor' }))).toBeNull();
    expect(
      parseRoomMessage(
        JSON.stringify({ type: 'room_state', peers: [{ id: 'p1' }, { name: 'No id' }, null] }),
      ),
    ).toEqual({ type: 'peers', peers: [{ id: 'p1', name: 'Participant' }] });
    expect(parseRoomMessage(JSON.stringify({ type: 'peer_joined', peer: { id: '' } }))).toBeNull();
    expect(parseRoomMessage(JSON.stringify({ type: 'peer_left', peerId: 'p1' }))).toEqual({
      type: 'left',
      peerId: 'p1',
    });
    expect(
      parseRoomMessage(JSON.stringify({ type: 'op', op: { code: 'x = 1', language: 7 } })),
    ).toEqual({ type: 'canvas', patch: { code: 'x = 1' } });
  });

  it('tracks who is in the room', () => {
    const ann: RoomPeer = { id: 'a', name: 'Ann' };
    const bo: RoomPeer = { id: 'b', name: 'Bo' };
    expect(peersAfter([], { type: 'peers', peers: [ann] })).toEqual([ann]);
    expect(peersAfter([ann], { type: 'joined', peer: bo })).toEqual([ann, bo]);
    const same = [ann];
    expect(peersAfter(same, { type: 'joined', peer: ann })).toBe(same);
    expect(peersAfter([ann, bo], { type: 'left', peerId: 'a' })).toEqual([bo]);
    expect(peersAfter([ann], { type: 'canvas', patch: {} })).toEqual([ann]);
  });
});

describe('recruitment links', () => {
  it('builds deep links and the guest invite', () => {
    expect(applicationLink('a 1')).toBe('/erp/recruitment/applications?record=a%201');
    expect(interviewRoomLink('s/1')).toBe('/erp/recruitment/interviews/s%2F1/canvas');
    expect(guestInviteUrl('', 'https://x.test')).toBe('');
    expect(guestInviteUrl('t k', 'https://x.test')).toBe('https://x.test/erp/interview/t%20k');
    expect(newRecordLink('applications')).toBe('/erp/recruitment/applications?new=1');
  });

  it('reads a page number from the URL, falling back to the first page', () => {
    expect(pageParam(null)).toBe(1);
    expect(pageParam('')).toBe(1);
    expect(pageParam('0')).toBe(1);
    expect(pageParam('-2')).toBe(1);
    expect(pageParam('2.5')).toBe(1);
    expect(pageParam('abc')).toBe(1);
    expect(pageParam('3')).toBe(3);
  });

  it('prefers a failure message over the fallback', () => {
    expect(errorText(new Error('Nope'), 'Fallback')).toBe('Nope');
    expect(errorText(new Error(''), 'Fallback')).toBe('Fallback');
    expect(errorText('boom', 'Fallback')).toBe('Fallback');
  });
});
