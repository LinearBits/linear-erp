// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { usePageShortcuts } from '@erp/components/pageKeys';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const TICKET = 'entity:Ticket:support-thread:t1';
const COMMENTS = 'entity:TicketComment:support-thread:t1';
const failing = new Set<string>();
const reloads = new Map<string, ReturnType<typeof vi.fn>>();
const reloadOf = (key: string) => {
  const existing = reloads.get(key);
  if (existing) return existing;
  const fresh = vi.fn();
  reloads.set(key, fresh);
  return fresh;
};
const answers: Record<string, unknown> = {
  [TICKET]: {
    id: 't1',
    ticket_number: 'TKT-000001',
    subject: 'Till offline',
    description: 'The till will not start.',
    status: 'open',
    priority: 'high',
    opened_at: '2026-12-01T09:00:00Z',
  },
  [COMMENTS]: {
    items: [
      {
        id: 'c1',
        ticket_id: 't1',
        body: 'Restart it twice.',
        internal: false,
        author_id: 'u1',
        status: 'active',
        created_at: '2026-12-01T10:00:00Z',
      },
    ],
    total: 1,
  },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const failed = key !== null && failing.has(key);
    return {
      data: key && !failed ? answers[key] : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      updatedAt: key && !failed ? Date.now() - 60_000 : null,
      reload: key ? reloadOf(key) : vi.fn(),
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  createEntity: vi.fn(),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));

import TicketPage from './TicketPage';

afterEach(() => {
  cleanup();
  failing.clear();
  reloads.clear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Shortcuts() {
  return (
    <output data-testid="shortcuts">
      {usePageShortcuts()
        .map((s) => `${s.key}: ${s.label}`)
        .join('; ')}
    </output>
  );
}

function renderTicket(path = '/erp/support/ticket?id=t1') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <TicketPage />
      <Shortcuts />
    </MemoryRouter>,
  );
}

function leavingIsHeld() {
  const leaving = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(leaving);
  return leaving.defaultPrevented;
}

describe('TicketPage', () => {
  it('asks for a ticket when none is picked', () => {
    renderTicket('/erp/support/ticket');
    expect(screen.getByText('No ticket picked')).toBeTruthy();
  });

  it('shows the conversation with dated messages and when it was read', () => {
    renderTicket();
    expect(screen.getByRole('region', { name: 'Till offline' })).toBeTruthy();
    const messages = screen.getByRole('list', { name: 'Messages' });
    expect(messages.textContent).toContain('The till will not start.');
    expect(messages.textContent).toContain('Restart it twice.');
    const times = messages.querySelectorAll('time');
    expect(times).toHaveLength(2);
    expect(times[1]?.getAttribute('dateTime')).toBe('2026-12-01T10:00:00.000Z');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('jumps to the reply box with r', () => {
    renderTicket();
    const box = screen.getByRole('textbox', { name: 'Reply' });
    expect(box.getAttribute('aria-keyshortcuts')).toBe('r');
    fireEvent.keyDown(document.body, { key: 'r' });
    expect(document.activeElement).toBe(box);
    expect(screen.getByTestId('shortcuts').textContent).toContain('r: Write a reply');
  });

  it('names the send shortcut on the reply box, where it works', () => {
    renderTicket();
    const box = screen.getByRole('textbox', { name: 'Reply' });
    const hint = document.getElementById(box.getAttribute('aria-describedby') ?? '');
    expect(hint?.textContent).toBe('⌘ or Ctrl + Enter sends');
    expect(
      screen.getByRole('button', { name: 'Send reply' }).getAttribute('aria-keyshortcuts'),
    ).toBeNull();
  });

  it('holds the tab open while a reply is drafted', () => {
    renderTicket();
    expect(leavingIsHeld()).toBe(false);
    const box = screen.getByRole('textbox', { name: 'Reply' });
    fireEvent.change(box, { target: { value: 'Try a restart' } });
    expect(leavingIsHeld()).toBe(true);
    fireEvent.change(box, { target: { value: '  ' } });
    expect(leavingIsHeld()).toBe(false);
  });

  it('asks before throwing away a closing note', () => {
    renderTicket();
    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    fireEvent.change(screen.getByRole('textbox', { name: /Closing note/ }), {
      target: { value: 'Customer fixed it' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText('Discard the note?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Keep writing' }));
    expect(screen.queryByText('Discard the note?')).toBeNull();
    expect(screen.getByRole<HTMLTextAreaElement>('textbox', { name: /Closing note/ }).value).toBe(
      'Customer fixed it',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Discard note' }));
    expect(screen.queryByRole('textbox', { name: /Closing note/ })).toBeNull();
  });

  it('shows a failed ticket read as the card with a retry', () => {
    failing.add(TICKET);
    renderTicket();
    expect(screen.getByRole('alert').textContent).toContain('This ticket could not load');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads.get(TICKET)).toHaveBeenCalledTimes(1);
    expect(reloads.get(COMMENTS)).toHaveBeenCalledTimes(1);
  });

  it('uses stored support.sla_policy targets instead of priority defaults when present', () => {
    const previous = answers[TICKET];
    answers[TICKET] = {
      ...(previous as Record<string, unknown>),
      priority: 'normal',
      raw_payload: {
        sla_policy: {
          first_response_hours: 2,
          first_response_due_at: '2026-12-01T11:00:00Z',
          resolution_hours: 12,
          resolution_due_at: '2026-12-01T21:00:00Z',
          escalation_role: 'supervisor',
        },
      },
    };
    try {
      renderTicket();
      expect(
        screen.getByText(
          /Policy targets: a reply within 2 h and a resolution within 12 h of opening\. Escalates to supervisor\./,
        ),
      ).toBeTruthy();
    } finally {
      answers[TICKET] = previous;
    }
  });
});
