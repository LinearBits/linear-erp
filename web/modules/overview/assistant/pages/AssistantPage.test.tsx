// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import type { AssistantAnswer, AssistantStatus, ChatTurn } from '../lib/assistant';

interface AskOptions {
  readonly method?: string;
  readonly body?: unknown;
  readonly signal?: AbortSignal;
}
type Ask = (path: string, options: AskOptions) => Promise<unknown>;

const state = vi.hoisted(() => ({
  status: null as AssistantStatus | null,
  error: null as string | null,
  loading: false,
  ask: null as unknown as Mock<Ask>,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({
    data: state.status,
    loading: state.loading,
    error: state.error,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  erpRequest: (path: string, options: AskOptions) => state.ask(path, options),
}));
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
  ErpPanel: ({ title, children }: { readonly title?: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import AssistantPage from './AssistantPage';

const available: AssistantStatus = {
  available: true,
  topics: [
    { name: 'receivables_aging', title: 'Receivables aging' },
    { name: 'collections_worklist', title: 'Collections worklist' },
    { name: 'low_stock', title: 'Low stock' },
  ],
};

const owed: AssistantAnswer = {
  text: 'Customers owe 1,250.50 as of 30 November 2026.\n\n- Nile Trading: 800.00 over 90 days',
  model: 'claude-opus-5-5',
  provider: 'anthropic',
  steps: [
    {
      tool: 'receivables_aging',
      title: 'Receivables aging',
      ok: true,
      input: { date_to: '2026-11-30' },
    },
  ],
};

const sent = (call: number): readonly ChatTurn[] =>
  (state.ask.mock.calls[call]?.[1] as { readonly body: { readonly messages: ChatTurn[] } }).body
    .messages;

const typeQuestion = (text: string) =>
  fireEvent.change(screen.getByLabelText('Your question'), { target: { value: text } });

beforeEach(() => {
  state.status = available;
  state.error = null;
  state.loading = false;
  state.ask = vi.fn<Ask>().mockResolvedValue(owed);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  resetErpSessionForTests();
});

describe('AssistantPage', () => {
  it('copies a question with its answer and lets it be edited without replacing a draft', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    render(<AssistantPage />);
    typeQuestion('How much are we owed?');
    fireEvent.click(screen.getByText('Ask'));
    fireEvent.click(await screen.findByRole('button', { name: 'Copy question and answer' }));
    expect(writeText).toHaveBeenCalledWith(`How much are we owed?\n\n${owed.text}`);
    const edit = screen.getByRole('button', { name: 'Edit question' });
    typeQuestion('New draft');
    expect(edit).toHaveProperty('disabled', true);
    typeQuestion('');
    fireEvent.click(edit);
    expect(screen.getByLabelText('Your question')).toHaveProperty('value', 'How much are we owed?');
    expect(state.ask).toHaveBeenCalledTimes(1);
  });

  it('blocks questions after a failed status refresh and counts UTF-8 bytes', () => {
    const view = render(<AssistantPage />);
    typeQuestion('س'.repeat(2047));
    expect(screen.getByText('2 bytes remaining')).toBeTruthy();
    state.error = 'Offline';
    view.rerender(<AssistantPage />);
    fireEvent.keyDown(screen.getByLabelText('Your question'), { key: 'Enter' });
    expect(state.ask).not.toHaveBeenCalled();
    expect(screen.getByText('Could not reach the assistant')).toBeTruthy();
  });

  it('offers first questions for what this person can ask about', () => {
    render(<AssistantPage />);
    const starters = within(screen.getByLabelText('Try asking'));
    expect(starters.getByText('Which customers should we chase for payment first?')).toBeTruthy();
    expect(starters.getByText('What is running out of stock?')).toBeTruthy();
    expect(starters.queryByText('Will we run short of cash in the next 13 weeks?')).toBeNull();
    expect(
      starters.getByText('It can read: Receivables aging, Collections worklist, Low stock.'),
    ).toBeTruthy();
    expect((screen.getByText('Ask').closest('button') as HTMLButtonElement).disabled).toBe(true);
  });

  it('asks, shows the answer and the reports it was read from', async () => {
    render(<AssistantPage />);
    typeQuestion('  How much are we owed?  ');
    fireEvent.click(screen.getByText('Ask'));

    expect(screen.getByText('Reading your reports…')).toBeTruthy();
    expect(screen.queryByLabelText('Try asking')).toBeNull();
    await waitFor(() => expect(screen.getByText(/Customers owe 1,250\.50/)).toBeTruthy());

    expect(state.ask).toHaveBeenCalledTimes(1);
    expect(state.ask.mock.calls[0]?.[0]).toBe('/api/v1/ai/assistant');
    expect(state.ask.mock.calls[0]?.[1]).toMatchObject({ method: 'POST', read: true });
    expect(sent(0)).toEqual([{ role: 'user', content: 'How much are we owed?' }]);
    const sources = within(screen.getByLabelText('Read from'));
    expect(sources.getByText('Receivables aging · to 2026-11-30')).toBeTruthy();
    expect((screen.getByLabelText('Your question') as HTMLTextAreaElement).value).toBe('');
  });

  it('sends the answered exchanges with a follow-up, on Enter', async () => {
    render(<AssistantPage />);
    typeQuestion('How much are we owed?');
    fireEvent.keyDown(screen.getByLabelText('Your question'), { key: 'Enter' });
    await waitFor(() => expect(screen.getByText(/Customers owe/)).toBeTruthy());

    typeQuestion('By whom?');
    // Shift+Enter is a new line, not a send.
    fireEvent.keyDown(screen.getByLabelText('Your question'), { key: 'Enter', shiftKey: true });
    expect(state.ask).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(screen.getByLabelText('Your question'), { key: 'Enter' });
    await waitFor(() => expect(state.ask).toHaveBeenCalledTimes(2));
    expect(sent(1)).toEqual([
      { role: 'user', content: 'How much are we owed?' },
      { role: 'assistant', content: owed.text },
      { role: 'user', content: 'By whom?' },
    ]);
  });

  it('says so when an answer read no report, a report failed or was cut', async () => {
    state.ask = vi.fn<Ask>().mockResolvedValue({ ...owed, steps: [] });
    render(<AssistantPage />);
    fireEvent.click(screen.getByText('What is running out of stock?'));
    await waitFor(() => expect(screen.getByText(/Answered without reading a report/)).toBeTruthy());
    cleanup();

    state.ask = vi.fn<Ask>().mockResolvedValue({
      ...owed,
      steps: [
        { tool: 'low_stock', title: 'Low stock', ok: true, partial: true },
        {
          tool: 'profit_and_loss',
          title: 'Profit and loss',
          ok: false,
          error: 'The signed-in person is not allowed to read this.',
        },
      ],
    });
    render(<AssistantPage />);
    fireEvent.click(screen.getByText('What is running out of stock?'));
    await waitFor(() => expect(screen.getByLabelText('Read from')).toBeTruthy());
    expect(screen.getByText(/Low stock: the result was too long to read whole/)).toBeTruthy();
    expect(
      screen.getByText(
        'Profit and loss could not be read. The signed-in person is not allowed to read this.',
      ),
    ).toBeTruthy();
  });

  it('shows a failure, leaves it out of the next question and asks again', async () => {
    state.ask = vi
      .fn<Ask>()
      .mockRejectedValueOnce(
        new ErpApiError('the AI model declined this request', 400, 'bad_request', {
          reason: 'refused',
        }),
      )
      .mockResolvedValue(owed);
    render(<AssistantPage />);
    typeQuestion('Tell me something');
    fireEvent.click(screen.getByText('Ask'));
    await waitFor(() => expect(screen.getByRole('alert').textContent).toMatch(/declined/));

    fireEvent.click(screen.getByText('Ask again'));
    await waitFor(() => expect(screen.getByText(/Customers owe/)).toBeTruthy());
    expect(screen.queryByRole('alert')).toBeNull();
    expect(sent(1)).toEqual([{ role: 'user', content: 'Tell me something' }]);
    expect(screen.getAllByText('Tell me something')).toHaveLength(1);
  });

  it('copies only the selected answer and gives a fallback when clipboard access fails', async () => {
    const writeText = vi
      .fn()
      .mockResolvedValueOnce(undefined)
      .mockRejectedValueOnce(new Error('Denied'));
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    render(<AssistantPage />);
    fireEvent.click(screen.getByText('What is running out of stock?'));
    const copy = await screen.findByRole('button', { name: 'Copy answer' });
    fireEvent.click(copy);
    expect(await screen.findByText('Copied')).toBeTruthy();
    expect(writeText).toHaveBeenCalledWith(owed.text);
    fireEvent.click(copy);
    expect(await screen.findByText('Select the answer and copy it manually.')).toBeTruthy();
    expect(screen.queryByText('Copied')).toBeNull();
  });

  it('keeps a draft through shortcuts and retries and restores keyboard focus', async () => {
    state.ask.mockRejectedValueOnce(new Error('Unavailable'));
    render(<AssistantPage />);
    const draft = screen.getByLabelText('Your question') as HTMLTextAreaElement;
    typeQuestion('My next question');
    fireEvent.click(screen.getByText('What is running out of stock?'));
    fireEvent.click(await screen.findByText('Ask again'));
    expect(await screen.findByText(/Customers owe/)).toBeTruthy();
    expect(draft.value).toBe('My next question');
    expect(document.activeElement).toBe(draft);
    fireEvent.click(screen.getByText('New conversation'));
    expect(draft.value).toBe('');
    expect(document.activeElement).toBe(draft);
  });

  it('drops earlier answers and drafts if the available reports change', async () => {
    const { rerender } = render(<AssistantPage />);
    fireEvent.click(screen.getByText('What is running out of stock?'));
    expect(await screen.findByText(/Customers owe/)).toBeTruthy();
    typeQuestion('Keep this private');
    state.status = { ...available, topics: available.topics.slice(2) };
    rerender(<AssistantPage />);
    expect(screen.queryByText(/Customers owe/)).toBeNull();
    expect((screen.getByLabelText('Your question') as HTMLTextAreaElement).value).toBe('');
    expect(screen.getByText('What is running out of stock?')).toBeTruthy();
  });

  it('isolates conversations across companies with identical report access', async () => {
    connectErpWorkspace({ tenantId: 'work', companyId: 'one' }, 'account');
    render(<AssistantPage />);
    fireEvent.click(screen.getByText('What is running out of stock?'));
    expect(await screen.findByText(/Customers owe/)).toBeTruthy();
    act(() => {
      connectErpWorkspace({ tenantId: 'work', companyId: 'two' }, 'account');
    });
    expect(screen.queryByText(/Customers owe/)).toBeNull();
    fireEvent.click(screen.getByText('What is running out of stock?'));
    expect(await screen.findByText(/Customers owe/)).toBeTruthy();
    expect(sent(1)).toHaveLength(1);
  });

  it('stops a question in flight and hands it back', async () => {
    state.ask = vi.fn<Ask>(
      (_path, options) =>
        new Promise((_resolve, reject) => {
          options.signal?.addEventListener('abort', () =>
            reject(new DOMException('aborted', 'AbortError')),
          );
        }),
    );
    render(<AssistantPage />);
    typeQuestion('A slow one');
    fireEvent.click(screen.getByText('Ask'));
    expect(screen.getByText('Reading your reports…')).toBeTruthy();
    // A second question cannot start while one is being answered.
    expect((screen.getByText('Ask').closest('button') as HTMLButtonElement).disabled).toBe(true);

    await act(async () => {
      fireEvent.click(screen.getByText('Stop'));
    });
    await waitFor(() => expect(screen.queryByText('Reading your reports…')).toBeNull());
    expect((screen.getByLabelText('Your question') as HTMLTextAreaElement).value).toBe(
      'A slow one',
    );
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('refuses a question longer than the server takes', () => {
    render(<AssistantPage />);
    typeQuestion('س'.repeat(2049));
    expect(screen.getByText('That question is too long. Shorten it to send it.')).toBeTruthy();
    expect((screen.getByText('Ask').closest('button') as HTMLButtonElement).disabled).toBe(true);
    fireEvent.keyDown(screen.getByLabelText('Your question'), { key: 'Enter' });
    expect(state.ask).not.toHaveBeenCalled();
    typeQuestion(' '.repeat(4096) + 'x');
    fireEvent.keyDown(screen.getByLabelText('Your question'), { key: 'Enter' });
    expect(state.ask).not.toHaveBeenCalled();
  });

  it('starts over', async () => {
    render(<AssistantPage />);
    typeQuestion('How much are we owed?');
    fireEvent.click(screen.getByText('Ask'));
    await waitFor(() => expect(screen.getByText(/Customers owe/)).toBeTruthy());
    fireEvent.click(screen.getByText('New conversation'));
    expect(screen.queryByText(/Customers owe/)).toBeNull();
    expect(screen.getByLabelText('Try asking')).toBeTruthy();
  });

  it('explains why it cannot answer this person', () => {
    state.status = { available: false, reason: 'not_configured', topics: [] };
    render(<AssistantPage />);
    expect(screen.getByText('The assistant is not set up')).toBeTruthy();
    expect(screen.queryByText(/ANTHROPIC_API_KEY/)).toBeNull();
    expect(screen.queryByRole('button', { name: 'New conversation' })).toBeNull();
    expect(screen.queryByLabelText('Your question')).toBeNull();
    cleanup();

    state.status = { available: false, reason: 'no_access', topics: [] };
    render(<AssistantPage />);
    expect(screen.getByText('Nothing the assistant can read for you')).toBeTruthy();
    cleanup();

    state.status = null;
    state.error = 'plugin "ai" is not enabled for this tenant';
    render(<AssistantPage />);
    expect(screen.getByText('Could not reach the assistant')).toBeTruthy();
  });

  it('renders ML citation badge, anomaly callouts, and safe draft proposals', async () => {
    state.ask = vi.fn<Ask>().mockResolvedValue({
      ...owed,
      steps: [
        {
          tool: 'ml_predictions',
          title: 'ML predictions',
          ok: true,
          input: { task: 'anomaly.ap_anomaly' },
        },
      ],
      callouts: [
        {
          title: 'AP anomaly on Bill B-9',
          detail: 'Scored 0.91 compared with baseline.',
          severity: 'bad',
          metric: '91% score',
          target_path: '/erp/finance/bills',
        },
      ],
      proposals: [
        {
          title: 'Review bill B-9',
          description: 'Confirm duplicate risk before payment.',
          entity: 'Bill',
          target_path: '/erp/finance/bills',
          prefill: { ref: 'B-9' },
        },
        {
          title: 'Unsafe external link',
          description: 'Must not expose href.',
          target_path: 'https://evil.example/steal',
        },
      ],
    });
    render(<AssistantPage />);
    typeQuestion('Spot anomalies');
    fireEvent.click(screen.getByText('Ask'));

    await waitFor(() => expect(screen.getByLabelText('Anomalies')).toBeTruthy());
    expect(screen.getByText('ML · ML predictions · task anomaly.ap_anomaly')).toBeTruthy();
    expect(screen.getByText('AP anomaly on Bill B-9')).toBeTruthy();
    expect(screen.getByText('91% score')).toBeTruthy();
    const proposals = within(screen.getByLabelText('Suggested actions'));
    expect(proposals.getAllByText('Draft · not executed')).toHaveLength(2);
    const draftLinks = proposals.getAllByRole('link', { name: 'Open draft' });
    expect(draftLinks).toHaveLength(1);
    expect(draftLinks[0]?.getAttribute('href')).toBe('/erp/finance/bills?ref=B-9');
  });
});
