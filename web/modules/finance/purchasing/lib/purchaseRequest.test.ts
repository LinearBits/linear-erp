import { expect, it } from 'vitest';
import { linesToOrder, requestLines } from './purchaseRequest';

const REQUEST = {
  id: 'r1',
  items: [
    { product_id: 'p1', description: 'Cola', quantity: 30 },
    {
      product_id: 'p2',
      description: 'Cups',
      quantity: 5,
      purchase_order_id: 'o1',
      order_number: 'PO-1',
    },
    { product_id: 'p3', description: 'Tape', quantity: 2 },
  ],
};
const usual = (productId: string) => (productId === 'p1' ? 's1' : '');

it('reads the lines in their place', () => {
  expect(requestLines(REQUEST).map((l) => [l.index, l.description, l.orderNumber])).toEqual([
    [0, 'Cola', ''],
    [1, 'Cups', 'PO-1'],
    [2, 'Tape', ''],
  ]);
  expect(requestLines({ id: 'r2', items: null })).toEqual([]);
});

it('rejects supplier and quantity values outside the purchase order contract', () => {
  const lines = requestLines(REQUEST).slice(0, 1);
  for (const quantity of ['1.00001', '0.00001', '10000000000']) {
    expect(linesToOrder(lines, new Map([[0, { quantity }]]), usual).error).toMatch(
      /four decimal places/,
    );
  }
  expect(linesToOrder(lines, new Map([[0, { supplier: '  ' }]]), usual).error).toContain(
    'Choose a supplier',
  );
  expect(
    linesToOrder(lines, new Map([[0, { quantity: '0.0001' }]]), usual).lines[0]?.quantity,
  ).toBe(0.0001);
});

it('orders what is ticked and not ordered yet, from the usual or the chosen supplier', () => {
  const lines = requestLines(REQUEST);
  expect(linesToOrder(lines, new Map(), usual).error).toBe('Choose a supplier for Tape.');
  expect(linesToOrder(lines, new Map([[2, { skip: true }]]), usual).lines).toEqual([
    { line: 0, supplier_id: 's1', quantity: 30 },
  ]);
  const choices = new Map([
    [0, { quantity: '36' }],
    [2, { supplier: 's2' }],
  ]);
  expect(linesToOrder(lines, choices, usual).lines).toEqual([
    { line: 0, supplier_id: 's1', quantity: 36 },
    { line: 2, supplier_id: 's2', quantity: 2 },
  ]);
  expect(linesToOrder(lines, new Map([[0, { quantity: '0' }]]), usual).error).toBe(
    'Enter a quantity above zero for Cola.',
  );
});
