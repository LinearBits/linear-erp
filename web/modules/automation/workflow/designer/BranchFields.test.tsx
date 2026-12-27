// @vitest-environment happy-dom
import { cleanup, fireEvent, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { choose, offered, openStep, optionsOf, serve, set, step } from './stepEditor.testkit';

beforeEach(() => serve());
afterEach(cleanup);

const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));
const ONE_CASE = { cases: [{ id: 'case-1', label: '', match: '' }] };

describe('BranchFields', () => {
  it('decides by a field that is chosen by name, with an exit for each of its values', () => {
    const { current } = openStep(
      step('by', 'branch', { selector: '{{entity.total}}', ...ONE_CASE }),
    );
    choose('Decide by', 'Status');
    expect(current().selector).toBe('{{entity.status}}');
    expect(optionsOf('When it is')).toEqual(['Choose', 'Draft', 'Confirmed', 'On hold']);
    press('Add every value');
    expect(current().cases?.map(({ label, match }) => [label, match])).toEqual([
      ['Draft', 'draft'],
      ['Confirmed', 'confirmed'],
      ['On hold', 'on_hold'],
    ]);
    // The exit that was there keeps its id, and so the step that is connected to it.
    expect(current().cases?.[0]?.id).toBe('case-1');
    expect(screen.queryByRole('button', { name: 'Add every value' })).toBeNull();
  });

  it('names an exit after its value until somebody gives it another name', () => {
    const { current } = openStep(
      step('by', 'branch', { selector: '{{entity.is_paid}}', ...ONE_CASE }),
    );
    set('When it is', 'true');
    expect(current().cases).toEqual([{ id: 'case-1', label: 'Yes', match: 'true' }]);
    set('Name of the exit', 'Paid already');
    set('When it is', 'false');
    expect(current().cases).toEqual([{ id: 'case-1', label: 'Paid already', match: 'false' }]);
    press('Remove Paid already');
    expect(current().cases).toEqual([]);
  });

  it('picks the record of a case by name, and types the value of a plain text', () => {
    const { current } = openStep(
      step('by', 'branch', { selector: '{{entity.customer_id}}', ...ONE_CASE }),
    );
    set('Value of case 1: Customer', 'c-1');
    expect(current().cases?.[0]?.match).toBe('c-1');
    choose('Decide by', 'Region');
    set('When it is', 'Cairo');
    expect(current().cases?.[0]).toMatchObject({ match: 'Cairo' });
  });

  it('keeps a selector that is written as text, and says what it is', () => {
    const { current } = openStep(
      step('by', 'branch', { selector: '{{entity.total > 100 ? "big" : "small"}}', ...ONE_CASE }),
    );
    expect(screen.getByText(/^Written as text\./)).toBeTruthy();
    expect(offered('Decide by')).toContain('Status');
    set('When it is', 'big');
    expect(current()).toMatchObject({
      selector: '{{entity.total > 100 ? "big" : "small"}}',
      cases: [{ id: 'case-1', match: 'big' }],
    });
  });
});
