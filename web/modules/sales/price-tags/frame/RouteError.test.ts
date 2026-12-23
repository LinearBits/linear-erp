import { isValidElement, type ReactElement, type ReactNode } from 'react';
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import { setNavigator } from '../components/app/appNavigation';
import { RouteError } from './RouteError';

const assign = vi.fn<(url: string) => void>();
const navigate = vi.fn<(to: string) => void>();
const events = new EventTarget();
let stopNav: (() => void) | null = null;

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    location: { pathname: '/erp/price-tags/editor', search: '', assign },
    addEventListener: events.addEventListener.bind(events),
    removeEventListener: events.removeEventListener.bind(events),
    dispatchEvent: events.dispatchEvent.bind(events),
  };
});

afterAll(() => {
  stopNav?.();
  delete (globalThis as { window?: unknown }).window;
});

beforeEach(() => {
  assign.mockReset();
  navigate.mockReset();
  stopNav?.();
  stopNav = setNavigator(navigate, createAppRuntime());
});

type Props = { children?: ReactNode; onClick?: () => void };

function textOf(node: ReactNode): string {
  if (typeof node === 'string' || typeof node === 'number') return `${node}`;
  if (Array.isArray(node)) return node.map(textOf).join('');
  if (isValidElement<Props>(node)) return textOf(node.props.children);
  return '';
}

function findButton(node: ReactNode, label: string): ReactElement<Props> {
  const stack: ReactNode[] = [node];
  while (stack.length > 0) {
    const next = stack.pop();
    if (Array.isArray(next)) stack.push(...next);
    else if (isValidElement<Props>(next)) {
      if (next.type === 'button' && textOf(next).includes(label)) return next;
      stack.push(next.props.children);
    }
  }
  throw new Error(`No "${label}" button`);
}

describe('route error card', () => {
  it('leaves a replaced build by loading the dashboard from the server', () => {
    const error = new TypeError(
      'Failed to fetch dynamically imported module: /assets/Editor-abc.js',
    );
    findButton(RouteError({ error, page: 'editor' }), 'Go to dashboard').props.onClick?.();
    expect(assign).toHaveBeenCalledWith('/erp/price-tags');
    expect(navigate).not.toHaveBeenCalled();
  });

  it('navigates in place after an ordinary render error', () => {
    const error = new Error('Cannot read properties of undefined');
    findButton(RouteError({ error, page: 'editor' }), 'Go to dashboard').props.onClick?.();
    expect(navigate).toHaveBeenCalledWith('/erp/price-tags', {});
    expect(assign).not.toHaveBeenCalled();
  });

  it('offers no way home from the dashboard itself', () => {
    expect(() =>
      findButton(RouteError({ error: new Error('x'), page: 'home' }), 'Go to dashboard'),
    ).toThrow();
  });
});
