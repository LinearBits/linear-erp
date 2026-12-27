// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { TextTemplatePayload } from '@linearbits/shared/templates/ui';
import { resetTemplateLibrariesForTests } from '@/lib/templates';
import { TextTemplateBar } from './TextTemplateBar';
import type { TextTemplatePart } from './textTemplate';
import type { TextTemplate } from './useTextTemplates';

const push = vi.hoisted(() => vi.fn());
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push }),
}));

const PARTS: readonly TextTemplatePart[] = [
  { key: 'subject', label: 'Subject' },
  { key: 'body', label: 'Message', multiline: true },
];
const TEMPLATES: readonly TextTemplate[] = [
  { id: 'subject', title: 'Only a subject', payload: { subject: 'Your order' } },
  { id: 'both', title: 'Whole message', payload: { subject: 'Your order', body: 'It is ready.' } },
  { id: 'asks', title: 'Order ready', payload: { body: 'Hello {{guest}}, it is ready.' } },
];

function pick(title: string, current: TextTemplatePayload) {
  const onUse = vi.fn();
  render(
    <TextTemplateBar
      surface="sheet-test"
      builtIn={TEMPLATES}
      parts={PARTS}
      label="Saved replies"
      current={current}
      onUse={onUse}
    />,
  );
  fireEvent.click(screen.getByRole('button', { name: 'Saved replies' }));
  fireEvent.click(screen.getByRole('button', { name: title }));
  const sheet = within(screen.getByRole('dialog', { name: title }));
  return {
    onUse,
    sheet,
    press: (name: string) => fireEvent.click(sheet.getByRole('button', { name })),
  };
}
const said = () => push.mock.lastCall?.[0] as string;

beforeEach(() => {
  push.mockClear();
  localStorage.clear();
  resetTemplateLibrariesForTests();
});
afterEach(cleanup);

describe('using a text over one that is there', () => {
  it('offers only to replace a one-line text, which nothing can be added to', () => {
    const { onUse, sheet, press } = pick('Only a subject', { subject: 'Mine', body: '' });
    expect(sheet.queryByRole('button', { name: 'Add below' })).toBeNull();
    press('Replace what is there');
    expect(onUse.mock.lastCall?.[0]).toMatchObject({ subject: 'Your order' });
    expect(said()).toBe('Text replaced');
  });

  it('names the one-line text that stayed when the rest was added', () => {
    const { onUse, press } = pick('Whole message', { subject: 'Mine', body: 'Hello.' });
    press('Add below');
    expect(onUse.mock.lastCall?.[0]).toEqual({ subject: 'Mine', body: 'Hello.\n\nIt is ready.' });
    expect(said()).toBe('Text added. Kept what you typed in Subject.');
  });

  it('says only that text was added when all of it was', () => {
    pick('Whole message', { subject: '', body: 'Hello.' }).press('Add below');
    expect(said()).toBe('Text added');
  });

  it('says so when the text was already there', () => {
    pick('Only a subject', { subject: 'Your order', body: '' }).press('Replace what is there');
    expect(push.mock.lastCall).toEqual(['Nothing changed. This text is already there.', 'info']);
  });
});

describe('answers nobody used yet', () => {
  const field = () => screen.getByLabelText<HTMLInputElement>('Guest');

  it('are there again after a look at the other templates', () => {
    const { press } = pick('Order ready', { subject: '', body: '' });
    fireEvent.change(field(), { target: { value: 'Mona' } });
    press('All templates');
    fireEvent.click(screen.getByRole('button', { name: 'Order ready' }));
    expect(field().value).toBe('Mona');
  });

  it('are not dropped by closing without a question', () => {
    const { press } = pick('Order ready', { subject: '', body: '' });
    fireEvent.change(field(), { target: { value: 'Mona' } });
    press('Cancel');
    expect(screen.getByText('The answers you gave here will be lost.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Keep editing' }));
    expect(field().value).toBe('Mona');
  });
});
