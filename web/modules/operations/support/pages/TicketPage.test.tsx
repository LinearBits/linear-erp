// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { usePageShortcuts } from '@erp/components/pageKeys';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const TICKET = 'entity:Ticket:support-thread:t1';
const COMMENTS = 'entity:TicketComment:support-thread:t1';
const TARGET = 'fn:getTicketReplyTarget:t1';
const failing = new Set<string>();
const stale = new Set<string>();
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
    category: 'outage',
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
  [TARGET]: { to: 'mona@example.com', emails: true },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const failed = key !== null && failing.has(key);
    return {
      data: key && !failed ? answers[key] : undefined,
      error: failed ? 'Offline' : null,
      lastError: key && stale.has(key) ? 'Offline' : null,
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
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCompany: () => ({ id: 'co-1', name: 'Nile Home Store', currency: 'EGP' }),
}));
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

import { callErpFunction, createEntity } from '@erp-platform/api/client';
import TicketPage from './TicketPage';

afterEach(() => {
  cleanup();
  failing.clear();
  stale.clear();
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

  it('says what the ticket is about', () => {
    renderTicket();
    expect(screen.getByText('Category').nextElementSibling?.textContent).toBe('Outage');
  });

  it('jumps to the reply box with r', () => {
    renderTicket();
    const box = screen.getByRole('textbox', { name: 'Reply' });
    expect(box.getAttribute('aria-keyshortcuts')).toBe('r');
    fireEvent.keyDown(document.body, { key: 'r' });
    expect(document.activeElement).toBe(box);
    expect(screen.getByTestId('shortcuts').textContent).toContain('r: Write a reply');
    expect(reloads.get(TICKET)).not.toHaveBeenCalled();
    box.blur();
    fireEvent.keyDown(document.body, { key: 'u' });
    expect(reloads.get(TICKET)).toHaveBeenCalledTimes(1);
  });

  it('keeps public and internal drafts separate while changing the audience', () => {
    renderTicket();
    const toggle = screen.getByRole('switch', { name: 'Internal note' });
    fireEvent.change(screen.getByRole('textbox', { name: 'Reply' }), {
      target: { value: 'Hello' },
    });
    fireEvent.click(toggle);
    const note = screen.getByRole('textbox', { name: /Internal note/ });
    expect(note).toHaveProperty('value', '');
    fireEvent.change(note, { target: { value: 'Check the warranty internally' } });
    fireEvent.click(toggle);
    expect(screen.getByRole('textbox', { name: 'Reply' })).toHaveProperty('value', 'Hello');
    fireEvent.click(toggle);
    expect(screen.getByRole('textbox', { name: /Internal note/ })).toHaveProperty(
      'value',
      'Check the warranty internally',
    );
  });

  it('names the send shortcut on the reply box, where it works', () => {
    renderTicket();
    const box = screen.getByRole('textbox', { name: 'Reply' });
    const hint = document.getElementById(
      (box.getAttribute('aria-describedby') ?? '').split(' ').at(-1) ?? '',
    );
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

  it('fills a saved reply from the ticket and sends nothing while a blank is left', () => {
    renderTicket();
    fireEvent.click(screen.getByRole('button', { name: 'Saved replies' }));
    fireEvent.click(screen.getByRole('button', { name: 'Your order is late' }));
    expect(screen.getByRole('dialog').textContent).toContain('Nile Home Store');
    fireEvent.change(screen.getByRole('textbox', { name: 'Order number' }), {
      target: { value: 'SO-7' },
    });
    // The first press points at what is missing; the second takes the text as it is.
    fireEvent.click(screen.getByRole('button', { name: 'Use this reply' }));
    expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'Why it is late' }));
    fireEvent.click(screen.getByRole('button', { name: 'Use it with blanks' }));
    const box = screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Reply' });
    expect(box.value).toContain('order SO-7 is late. [[Why it is late]]');
    fireEvent.click(screen.getByRole('button', { name: 'Send reply' }));
    expect(screen.getByRole('alert').textContent).toContain(
      'Fill in the blanks first: Why it is late, New delivery day.',
    );
    expect(vi.mocked(createEntity)).not.toHaveBeenCalled();
  });

  it('keeps what was typed when a saved reply is added, and turns a note into a note', () => {
    renderTicket();
    const box = screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Reply' });
    fireEvent.change(box, { target: { value: 'Called twice.' } });
    fireEvent.click(screen.getByRole('button', { name: 'Saved replies' }));
    fireEvent.click(screen.getByRole('button', { name: 'Hand over to a colleague' }));
    fireEvent.click(screen.getByRole('button', { name: 'Add below' }));
    fireEvent.click(screen.getByRole('button', { name: 'Use it with blanks' }));
    const note = screen.getByRole<HTMLTextAreaElement>('textbox', { name: /Internal note/ });
    expect(note.value.startsWith('Called twice.\n\nHanding ')).toBe(true);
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

  describe('emailing the reply', () => {
    const originals = { ...answers };
    afterEach(() => {
      Object.assign(answers, originals);
      vi.mocked(callErpFunction).mockReset();
      vi.mocked(createEntity).mockReset();
    });
    const withDelivery = (fields: Record<string, unknown>) => {
      const page = originals[COMMENTS] as { items: Record<string, unknown>[] };
      answers[COMMENTS] = { items: [{ ...page.items[0], ...fields }], total: 1 };
    };

    it('filters messages by text and delivery and focuses the latest visible message', () => {
      const page = originals[COMMENTS] as { items: Record<string, unknown>[] };
      answers[COMMENTS] = {
        items: [
          { ...page.items[0], email_status: 'failed', email_to: 'old@example.com' },
          { ...page.items[0], id: 'c2', internal: true, body: 'Private handover' },
        ],
        total: 2,
      };
      renderTicket();
      fireEvent.change(screen.getByLabelText('Search conversation'), {
        target: { value: 'restart old' },
      });
      expect(screen.getByText('1 of 3 shown')).toBeTruthy();
      fireEvent.click(screen.getByRole('button', { name: 'Latest shown' }));
      expect(document.activeElement?.textContent).toContain('Restart it twice.');
      fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
      fireEvent.change(screen.getByLabelText('Message type'), { target: { value: 'undelivered' } });
      expect(screen.queryByText('Private handover')).toBeNull();
      expect(screen.getByText('1 of 3 shown')).toBeTruthy();
      fireEvent.change(screen.getByLabelText('Message type'), { target: { value: 'note' } });
      fireEvent.click(screen.getByRole('switch', { name: 'Show internal notes' }));
      expect(screen.queryByText('Private handover')).toBeNull();
      expect(screen.getByText('2 of 2 shown')).toBeTruthy();
    });

    it('blocks public sends and retries when the recipient could not refresh but still allows notes', () => {
      withDelivery({ email_status: 'failed', email_to: 'old@example.com' });
      stale.add(TARGET);
      renderTicket();
      const box = screen.getByRole('textbox', { name: 'Reply' });
      fireEvent.change(box, { target: { value: 'Hello' } });
      fireEvent.keyDown(box, { key: 'Enter', ctrlKey: true });
      expect(screen.getByRole('button', { name: 'Send reply' })).toHaveProperty('disabled', true);
      expect(screen.queryByRole('button', { name: /Send again/ })).toBeNull();
      expect(createEntity).not.toHaveBeenCalled();
      fireEvent.click(screen.getByRole('switch', { name: 'Internal note' }));
      fireEvent.change(screen.getByRole('textbox', { name: /Internal note/ }), {
        target: { value: 'Check destination' },
      });
      expect(screen.getByRole('button', { name: 'Add note' })).toHaveProperty('disabled', false);
    });

    it('names who gets the reply before it is sent, and that a note stays inside', () => {
      renderTicket();
      expect(screen.getByText('Emailed to mona@example.com')).toBeTruthy();
      fireEvent.click(screen.getByRole('switch', { name: 'Internal note' }));
      expect(screen.getByText('Only your team sees a note. It is never emailed.')).toBeTruthy();
      expect(screen.queryByText('Emailed to mona@example.com')).toBeNull();
    });

    it('says a reply is only saved when there is nowhere to send it', () => {
      answers[TARGET] = { to: '', emails: false, reason: 'There is no email address.' };
      renderTicket();
      expect(screen.getByText('Saved on the ticket only. There is no email address.')).toBeTruthy();
      expect(screen.getByRole('button', { name: 'Save reply' })).toBeTruthy();
      expect(screen.queryByRole('button', { name: 'Send reply' })).toBeNull();
    });

    it('shows that a reply was delivered', () => {
      withDelivery({
        email_status: 'sent',
        email_to: 'mona@example.com',
        email_sent_at: '2026-12-01T10:00:09Z',
      });
      renderTicket();
      expect(screen.getByRole('list', { name: 'Messages' }).textContent).toContain(
        'Emailed to mona@example.com',
      );
      expect(screen.queryByRole('button', { name: 'Send again' })).toBeNull();
    });

    it('sends a failed reply again and reads the thread again', async () => {
      withDelivery({
        email_status: 'failed',
        email_to: 'typo@example.com',
        email_error: 'The mail server refused this address.',
      });
      vi.mocked(callErpFunction).mockResolvedValue({});
      renderTicket();
      const messages = screen.getByRole('list', { name: 'Messages' });
      expect(messages.textContent).toContain('Not delivered to typo@example.com');
      expect(messages.textContent).toContain('The mail server refused this address.');
      await act(async () => {
        fireEvent.click(screen.getByRole('button', { name: 'Send again to mona@example.com' }));
      });
      expect(callErpFunction).toHaveBeenCalledWith('resendTicketReply', { id: 'c1' });
      expect(reloads.get(COMMENTS)).toHaveBeenCalledTimes(1);
    });

    it('never shows a delivery on an internal note', () => {
      withDelivery({ internal: true, email_status: 'sent', email_to: 'mona@example.com' });
      answers[TARGET] = undefined;
      renderTicket();
      expect(screen.getByRole('list', { name: 'Messages' }).textContent).not.toContain('Emailed');
    });

    it('reads the thread again while a reply is on its way', () => {
      vi.useFakeTimers();
      try {
        withDelivery({
          created_at: new Date().toISOString(),
          email_status: 'queued',
          email_to: 'mona@example.com',
        });
        renderTicket();
        expect(screen.getByText('Sending to mona@example.com')).toBeTruthy();
        act(() => {
          vi.advanceTimersByTime(3000);
        });
        expect(reloads.get(COMMENTS)).toHaveBeenCalledTimes(1);
      } finally {
        vi.useRealTimers();
      }
    });

    it('stops the first-reply clock at the time the server recorded', () => {
      answers[TICKET] = {
        ...(originals[TICKET] as Record<string, unknown>),
        first_response_at: '2026-12-01T09:30:00Z',
      };
      answers[COMMENTS] = { items: [], total: 0 };
      renderTicket();
      expect(screen.getAllByText('Met in 30 m').length).toBeGreaterThan(0);
    });
  });
});
