/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetTemplateLibrariesForTests } from '@/lib/templates';

const mocks = vi.hoisted(() => ({ create: vi.fn(), canCreate: true, keys: [] as string[] }));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  createEntity: mocks.create,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCompany: () => ({ id: 'co-1', name: 'Nile Home Store', currency: 'EGP' }),
  useErpCan: () => (permission: string) =>
    permission !== 'customercampaign:create' || mocks.canCreate,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key) mocks.keys.push(key);
    return {
      data: key
        ? {
            members: 5,
            will_get: 3,
            no_consent: 2,
            no_email: 0,
            doubles: 0,
            per_day: 100,
            mail_ready: true,
          }
        : undefined,
      loading: false,
      error: null,
      errorStatus: null,
      reload: vi.fn(),
    };
  },
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ value, onChange }: { value: string; onChange: (id: string) => void }) => (
    <input aria-label="Segment" value={value} onChange={(event) => onChange(event.target.value)} />
  ),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));
import NewCampaignPage from './NewCampaignPage';

function Where() {
  const { pathname, search } = useLocation();
  return <output aria-label="Location">{pathname + search}</output>;
}
const show = (search = '') =>
  render(
    <MemoryRouter initialEntries={[`/erp/customers/campaign-new${search}`]}>
      <NewCampaignPage />
      <Where />
    </MemoryRouter>,
  );
const box = (name: string | RegExp) => screen.getByRole<HTMLInputElement>('textbox', { name });

beforeEach(() => {
  mocks.keys.length = 0;
  mocks.canCreate = true;
  resetTemplateLibrariesForTests();
  mocks.create.mockReset();
  mocks.create.mockResolvedValue({ id: 'c-9' });
});
afterEach(cleanup);

describe('NewCampaignPage', () => {
  it('previews eligible recipients for the selected segment and clears it when removed', () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Start with an empty message' }));
    fireEvent.change(box('Segment'), { target: { value: 's2' } });
    expect(mocks.keys).toContain('customers:campaign-preview:s2');
    expect(screen.getByText('3 people')).toBeTruthy();
    expect(screen.getByText('2 did not agree to offers')).toBeTruthy();
    fireEvent.change(box('Segment'), { target: { value: '' } });
    expect(screen.queryByText('3 people')).toBeNull();
  });

  it('renders a sample name without changing any saved message text', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Start with an empty message' }));
    fireEvent.change(box('Subject'), { target: { value: 'Hello {name}' } });
    fireEvent.change(box(/^Message/), { target: { value: 'Welcome {name}' } });
    fireEvent.change(box('Example customer name'), { target: { value: 'Ana $&' } });
    expect(screen.getByText('Hello Ana $&')).toBeTruthy();
    expect(screen.getByText('Welcome Ana $&')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith(
        'CustomerCampaign',
        expect.objectContaining({
          subject: 'Hello {name}',
          message: 'Welcome {name}',
        }),
      ),
    );
  });

  it('refuses unsafe links and allows only one pending save', () => {
    mocks.create.mockImplementation(() => new Promise(() => undefined));
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Start with an empty message' }));
    fireEvent.change(box(/^Button/), { target: { value: 'See it' } });
    const url = box('Where the button goes');
    fireEvent.change(url, { target: { value: 'javascript:alert(1)' } });
    const form = url.closest('form')!;
    fireEvent.submit(form);
    expect(mocks.create).not.toHaveBeenCalled();
    expect(screen.getByRole('alert').textContent).toContain('HTTPS');
    fireEvent.change(url, { target: { value: 'https://example.com/shop' } });
    fireEvent.submit(form);
    fireEvent.submit(form);
    expect(mocks.create).toHaveBeenCalledTimes(1);
  });

  it('requires campaign creation permission', () => {
    mocks.canCreate = false;
    show();
    expect(screen.getByText('Campaign creation access is required.')).toBeTruthy();
    expect(mocks.keys).toHaveLength(0);
  });

  it('fills a message, keeps the name mark for the server, and saves a draft', async () => {
    show('?segment=seg-1');
    fireEvent.click(screen.getByRole('button', { name: 'Birthday' }));
    const sheet = within(screen.getByRole('dialog', { name: 'Birthday' }));
    fireEvent.click(sheet.getByRole('button', { name: '20% off' }));
    fireEvent.click(sheet.getByRole('button', { name: 'in our store' }));
    fireEvent.change(sheet.getByLabelText('Where the button goes'), {
      target: { value: 'https://example.com/birthday' },
    });
    fireEvent.click(sheet.getByRole('button', { name: 'Use this message' }));

    expect(box('Subject').value).toBe('Happy birthday, {name}');
    expect(box(/^Message/).value).toContain('**20% off your order**');
    expect(box(/^Message/).value).toContain('all of us at Nile Home Store.');
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    await waitFor(() =>
      expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
        '/erp/customers/campaign?id=c-9',
      ),
    );
    const [entity, sent] = mocks.create.mock.calls[0] as [string, Record<string, string>];
    expect(entity).toBe('CustomerCampaign');
    expect(sent).toMatchObject({
      segment_id: 'seg-1',
      subject: 'Happy birthday, {name}',
      button_url: 'https://example.com/birthday',
      track_engagement: true,
    });
    expect(sent['name']).toMatch(/^Birthday, /);
    expect(`${sent['subject']}${sent['message']}`).not.toMatch(/\{\{|\[\[/);
  });

  it('saves nothing while a blank or half a button is left', () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Start with an empty message' }));
    fireEvent.change(box('Subject'), { target: { value: '[[Offer]] for you' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    expect(screen.getByRole('alert').textContent).toContain('Fill in the blanks first: Offer.');
    fireEvent.change(box('Subject'), { target: { value: 'For you' } });
    fireEvent.change(box(/^Button/), { target: { value: 'See it' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    expect(screen.getByRole('alert').textContent).toContain('A button needs both');
    expect(mocks.create).not.toHaveBeenCalled();
  });

  it('keeps a message as your own template and offers it first', () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Start with an empty message' }));
    fireEvent.change(box('Subject'), { target: { value: 'Friday is fish day' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
    const dialog = within(screen.getByRole('dialog', { name: 'Save as template' }));
    fireEvent.change(dialog.getByRole('textbox', { name: /^Name/ }), {
      target: { value: 'Fish day' },
    });
    fireEvent.click(dialog.getByRole('button', { name: 'Save template' }));
    fireEvent.click(screen.getByRole('button', { name: 'Other messages' }));
    const list = within(screen.getByRole('dialog', { name: 'Campaign messages' }));
    expect(list.getAllByRole('heading', { level: 3 })[0]?.textContent).toBe('Fish day');
  });
});
