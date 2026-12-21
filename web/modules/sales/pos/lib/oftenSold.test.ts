// @vitest-environment happy-dom
import { beforeEach, expect, it } from 'vitest';
import { oftenSold, recordSold } from './oftenSold';

beforeEach(() => window.localStorage.clear());

it('ranks products by the sales they were in, for each register on its own', () => {
  recordSold('r1', ['tea', 'tea', 'mug']);
  recordSold('r1', ['mug']);
  recordSold('r2', ['pen']);
  expect(oftenSold('r1')).toEqual(['mug', 'tea']);
  expect(oftenSold('r1', 1)).toEqual(['mug']);
  expect(oftenSold('r2')).toEqual(['pen']);
});

it('starts over from a store it cannot read', () => {
  window.localStorage.setItem('pos:often:r1', '{"broken');
  expect(oftenSold('r1')).toEqual([]);
  recordSold('r1', ['tea']);
  expect(oftenSold('r1')).toEqual(['tea']);
});
