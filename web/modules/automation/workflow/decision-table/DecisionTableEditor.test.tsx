// @vitest-environment happy-dom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { DecisionTableEditor } from './DecisionTableEditor';
import type { DecisionTableDoc } from './model';

const DOC: DecisionTableDoc = {
  hitPolicy: 'first',
  inputs: ['amount'],
  outputs: ['fee'],
  rules: [
    { id: 'r1', when: { amount: { op: '>=', value: '100' } }, then: { fee: '5' } },
    { id: 'r2', when: { amount: { op: 'any', value: '' } }, then: { fee: '1' } },
  ],
};

let latest: DecisionTableDoc = DOC;

function Harness({ doc }: { readonly doc: DecisionTableDoc }) {
  const [value, setValue] = useState(doc);
  const [name, setName] = useState('Fees');
  latest = value;
  return (
    <DecisionTableEditor
      name={name}
      onNameChange={setName}
      doc={value}
      onChange={setValue}
      onSave={() => undefined}
      busy={false}
      saving={false}
    />
  );
}

const box = (name: string) => screen.getByRole('textbox', { name }) as HTMLInputElement;
const type = (name: string, value: string) => fireEvent.change(box(name), { target: { value } });
const view = (name: string) => fireEvent.click(screen.getByRole('button', { name }));
const result = () => screen.getByRole('region', { name: 'Scenario result' }).textContent;

afterEach(cleanup);

describe('DecisionTableEditor', () => {
  it('does not open the JSON view on a condition with no value, which would come back as Any', () => {
    render(<Harness doc={DOC} />);
    type('Row 1 amount value', '');
    view('JSON');
    expect(screen.queryByRole('textbox', { name: /Decision table JSON/ })).toBeNull();
    expect(screen.getByRole('alert').textContent).toContain(
      'Row 1, amount has a condition with no value, which the JSON view cannot show.',
    );
    expect(latest.rules[0]?.when['amount']).toEqual({ op: '>=', value: '' });

    // Once the cell is finished the notice goes and the view opens.
    type('Row 1 amount value', '250');
    expect(screen.queryByRole('alert')).toBeNull();
    view('JSON');
    expect(box('Decision table JSON').value).toContain('">=": 250');
    view('Visual grid');
    expect(latest.rules[0]?.when['amount']).toEqual({ op: '>=', value: '250' });
  });

  it('says on the cell why it cannot be stored', () => {
    render(<Harness doc={DOC} />);
    expect(box('Row 1 amount value').getAttribute('aria-invalid')).toBeNull();

    type('Row 1 amount value', '12345678901234567890');
    const cell = box('Row 1 amount value');
    expect(cell.getAttribute('aria-invalid')).toBe('true');
    expect(document.getElementById(cell.getAttribute('aria-describedby') ?? '')?.textContent).toBe(
      '12345678901234567890 has more than 15 digits, more than a number keeps exactly. Shorten it, or put it in double quotes if it is text, like an ID.',
    );
    type('Row 1 amount value', '123456789012345');
    expect(box('Row 1 amount value').getAttribute('aria-invalid')).toBeNull();

    type('Row 2 output fee', '1234567890123456');
    const output = box('Row 2 output fee');
    expect(output.getAttribute('aria-invalid')).toBe('true');
    expect(
      document.getElementById(output.getAttribute('aria-describedby') ?? '')?.textContent,
    ).toContain('has more than 15 digits');
    type('Row 2 output fee', '"1234567890123456"');
    expect(box('Row 2 output fee').getAttribute('aria-invalid')).toBeNull();

    type('Row 1 amount value', 'lots');
    expect(
      document.getElementById(box('Row 1 amount value').getAttribute('aria-describedby') ?? '')
        ?.textContent,
    ).toBe('≥ compares numbers, and lots is not one.');
  });

  it('edits formula cells as typed and leaves them out of the instant preview', () => {
    render(<Harness doc={DOC} />);
    expect(result()).toContain('"fee": 5');

    fireEvent.change(screen.getByRole('combobox', { name: 'Row 1 amount operator' }), {
      target: { value: 'expr' },
    });
    type('Row 1 amount value', '> credit_limit');
    type('Row 1 output fee', '= amount * 0.02');
    expect(latest.rules[0]).toMatchObject({
      when: { amount: { op: 'expr', value: '> credit_limit' } },
      then: { fee: '= amount * 0.02' },
    });
    expect(box('Row 1 amount value').getAttribute('aria-invalid')).toBeNull();
    expect(box('Row 1 output fee').getAttribute('aria-invalid')).toBeNull();
    expect(screen.getByText('No instant preview')).toBeTruthy();
    expect(result()).toContain('This table has 2 formula cells, which only the rule engine reads.');
    expect(screen.queryByText('Matches the test input:', { exact: false })).toBeNull();

    // The formulas go through the JSON view and back unchanged.
    view('JSON');
    expect(box('Decision table JSON').value).toContain('"expr": "> credit_limit"');
    view('Visual grid');
    expect(box('Row 1 amount value').value).toBe('> credit_limit');
    expect(box('Row 1 output fee').value).toBe('= amount * 0.02');

    type('Row 1 output fee', '=');
    expect(
      document.getElementById(box('Row 1 output fee').getAttribute('aria-describedby') ?? '')
        ?.textContent,
    ).toBe('Type the formula after =, or clear the cell.');
  });
});
