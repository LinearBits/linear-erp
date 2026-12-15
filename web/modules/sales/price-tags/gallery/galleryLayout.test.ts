import { describe, expect, it } from 'vitest';
import { cardPreviewBox } from './galleryLayout';

describe('cardPreviewBox', () => {
  it('fits the preview inside the measured card, less its padding', () => {
    expect(cardPreviewBox('comfortable', 256)).toEqual({ width: 204, height: 150 });
    expect(cardPreviewBox('compact', 176)).toEqual({ width: 140, height: 92 });
  });

  it('uses a typical card before the grid is measured', () => {
    expect(cardPreviewBox('comfortable', 0)).toEqual({ width: 196, height: 150 });
    expect(cardPreviewBox('compact', 0)).toEqual({ width: 140, height: 92 });
  });

  it('keeps previews readable in narrow cells and bounded in wide ones', () => {
    expect(cardPreviewBox('comfortable', 120)).toEqual({ width: 140, height: 150 });
    expect(cardPreviewBox('comfortable', 640)).toEqual({ width: 300, height: 150 });
    expect(cardPreviewBox('compact', 80)).toEqual({ width: 96, height: 92 });
    expect(cardPreviewBox('compact', 400)).toEqual({ width: 220, height: 92 });
  });
});
