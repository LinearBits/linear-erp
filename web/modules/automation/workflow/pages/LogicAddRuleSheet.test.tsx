// @vitest-environment happy-dom
import { cleanup, fireEvent, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  answers,
  choose,
  entry,
  fails,
  openWorkspace,
  PLACES,
  press,
  show,
  type,
} from './ruleServer.testkit';
import { readLogicCatalog } from '../lib/logicCatalog';
import { LogicAddRuleSheet } from './LogicAddRuleSheet';

const LARGE = readLogicCatalog({
  entries: [entry('record.salesorder.create', 'Large orders', { source: 'company_override' })],
});
const onAdd = vi.fn();
const onOpenRule = vi.fn();

const open = (place = '') =>
  show(
    '/',
    <LogicAddRuleSheet
      place={place}
      startShape="table"
      rules={LARGE}
      onAdd={onAdd}
      onOpenRule={onOpenRule}
      onClose={vi.fn()}
    />,
  );
const moments = () => screen.queryAllByRole<HTMLInputElement>('radio', { name: /^(When|Before) / });

beforeEach(() => {
  openWorkspace();
  onAdd.mockClear();
  onOpenRule.mockClear();
  answers({ 'GET /logic/places': () => PLACES });
});
afterEach(cleanup);

describe('adding a rule of one’s own', () => {
  it('asks what it is about first, and says what is missing', async () => {
    await open();
    expect(moments()).toEqual([]);
    await press('Write the rule');
    expect(screen.getByText('Choose what the rule is about.')).toBeTruthy();
    expect(screen.getByText('Give the rule a name.')).toBeTruthy();
    expect(onAdd).not.toHaveBeenCalled();
  });

  it('offers records and actions under their app, and finds them by name', async () => {
    await open();
    const picker = screen.getByRole('combobox', { name: 'What is it about?' });
    fireEvent.focus(picker);
    expect(screen.getAllByRole('option').map((option) => option.textContent)).toEqual([
      'Customer',
      'Sell membership',
      'Sales order',
    ]);
    expect(screen.getByText('Memberships')).toBeTruthy();
    fireEvent.change(picker, { target: { value: 'order' } });
    expect(screen.getAllByRole('option').map((option) => option.textContent)).toEqual([
      'Sales order',
    ]);
  });

  it('takes the first moment until another is chosen, and never one of another record', async () => {
    await open();
    choose('What is it about?', /Sales order/);
    expect(moments().map((moment) => moment.checked)).toEqual([true, false]);
    fireEvent.click(moments()[1]!);
    choose('What is it about?', /^Customer/);
    expect(moments().map((moment) => moment.checked)).toEqual([true]);
    type(/What do you call it\?/, ' Tax number ');
    await press('Write the rule');
    expect(onAdd).toHaveBeenCalledWith('record.customer.create', {
      name: 'Tax number',
      shape: 'table',
    });
  });

  // A place holds one rule: another one there would take its place without a word.
  it('leads to the rule that is there already', async () => {
    await open('record.salesorder.create');
    expect(screen.getByText('“Large orders” is asked at this moment')).toBeTruthy();
    expect(screen.queryByLabelText(/What do you call it\?/)).toBeNull();
    await press('Open that rule');
    expect(onOpenRule).toHaveBeenCalledWith('record.salesorder.create');
    expect(onAdd).not.toHaveBeenCalled();
  });

  it('says so when a link names a place that is not there', async () => {
    await open('record.spaceship.create');
    expect(screen.getByText('No rule can stand at the place this link names')).toBeTruthy();
    choose('What is it about?', /^Customer/);
    expect(screen.queryByText('No rule can stand at the place this link names')).toBeNull();
  });

  it('does not pass a failed read off as a company without places', async () => {
    answers({ 'GET /logic/places': fails('The server is away.') });
    await open();
    expect(screen.getByText('Could not load the places a rule can stand.')).toBeTruthy();
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Write the rule' }).disabled).toBe(
      true,
    );
  });
});
