import { expect, it } from 'vitest';
import { readTransferLink, TRANSFER_LINK_LINES, transferLink } from './transferDraft';

const read = (link: string) => readTransferLink(new URL(link, 'https://shop.test').searchParams);

it('carries a transfer to the new transfer form', () => {
  const draft = {
    from: 'main',
    to: 'north',
    items: [
      { productId: 'p1', variantId: '', quantity: 6 },
      { productId: 'p2', variantId: 'v1', quantity: 2.5 },
    ],
  };
  expect(read(transferLink(draft))).toEqual(draft);
});

it('keeps the address short and drops what cannot move', () => {
  const item = { productId: 'p1', variantId: '', quantity: 1 };
  const items = Array.from({ length: TRANSFER_LINK_LINES + 5 }, () => item);
  expect(read(transferLink({ from: 'a', to: 'b', items }))?.items).toHaveLength(
    TRANSFER_LINK_LINES,
  );
  expect(read('/x?from=a&to=b&item=p1%7C%7C0&item=%7C%7C4&item=p2%7C%7Cmany')?.items).toEqual([]);
  expect(read('/x?from=a&to=a')).toBeNull();
  expect(read('/x')).toBeNull();
});
