import { useEffect, useRef, useState } from 'react';
import {
  displayChannelName,
  parseDisplayMessage,
  type DisplayMessage,
  type DisplayState,
} from './customerDisplay';

const channelsSupported = () => typeof BroadcastChannel !== 'undefined';

/** What the till shows; the publisher stamps when it was sent. */
export type DisplayDraft = Omit<DisplayState, 'at'>;

/**
 * The till's side: posts `state` to the register's display channel whenever
 * it changes, answers a display's `hello` with the latest state, and tells
 * displays it closed when the Sell screen goes away.
 */
export function useDisplayPublisher(registerId: string | null, state: DisplayDraft | null): void {
  const channel = useRef<BroadcastChannel | null>(null);
  const latest = useRef<DisplayState | null>(null);

  useEffect(() => {
    if (!registerId || !channelsSupported()) return undefined;
    const open = new BroadcastChannel(displayChannelName(registerId));
    channel.current = open;
    open.onmessage = (event: MessageEvent) => {
      if (parseDisplayMessage(event.data)?.type === 'hello' && latest.current) {
        open.postMessage({ type: 'state', state: latest.current } satisfies DisplayMessage);
      }
    };
    return () => {
      open.postMessage({ type: 'closed', registerId, at: Date.now() } satisfies DisplayMessage);
      open.close();
      if (channel.current === open) channel.current = null;
    };
  }, [registerId]);

  useEffect(() => {
    const stamped = state ? { ...state, at: Date.now() } : null;
    if (!stamped && latest.current && registerId && latest.current.registerId === registerId) {
      channel.current?.postMessage({
        type: 'closed',
        registerId,
        at: Date.now(),
      } satisfies DisplayMessage);
    }
    latest.current = stamped;
    if (stamped)
      channel.current?.postMessage({ type: 'state', state: stamped } satisfies DisplayMessage);
  }, [state, registerId]);
}

/**
 * A display's side: the latest state each register's till posted, keyed by
 * register id. Opening asks every till for its current state.
 */
export function useDisplaySubscriber(
  registerIds: readonly string[],
  reconnect = 0,
): Readonly<Record<string, DisplayState>> {
  const [states, setStates] = useState<Readonly<Record<string, DisplayState>>>({});
  const key = [...registerIds].sort().join(',');

  useEffect(() => {
    if (!key || !channelsSupported()) return undefined;
    const channels = key.split(',').map((registerId) => {
      const channel = new BroadcastChannel(displayChannelName(registerId));
      channel.onmessage = (event: MessageEvent) => {
        const message = parseDisplayMessage(event.data);
        if (message?.type === 'state' && message.state.registerId === registerId) {
          setStates((current) =>
            (current[registerId]?.at ?? 0) > message.state.at
              ? current
              : { ...current, [registerId]: message.state },
          );
        } else if (message?.type === 'closed' && message.registerId === registerId) {
          setStates((current) => {
            if ((current[registerId]?.at ?? 0) > message.at) return current;
            const next = { ...current };
            delete next[registerId];
            return next;
          });
        }
      };
      channel.postMessage({ type: 'hello' } satisfies DisplayMessage);
      return channel;
    });
    return () => {
      for (const channel of channels) channel.close();
    };
  }, [key, reconnect]);

  return states;
}

export function displayChannelsSupported(): boolean {
  return channelsSupported();
}
