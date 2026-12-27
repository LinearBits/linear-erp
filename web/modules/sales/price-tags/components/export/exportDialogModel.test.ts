import { describe, expect, it } from 'vitest';
import type { LabelData, Product, SheetConfig } from '../../lib/types';
import { MM_TO_PX } from '../../lib/units';
import { MIN_ZOOM } from '../sheet/sheetPreviewModel';
import {
  FORMATS,
  FORMAT_GROUPS,
  PRINTABLE_FORMATS,
  PROJECT_THUMB_BOX,
  ZIP_THUMB_BOX,
  alignmentFileName,
  copiesAsImage,
  defaultExportFormat,
  describeExportError,
  designNamedEntryCount,
  designNamedNotice,
  droppedCharactersNotice,
  exportFileName,
  exportSpecRows,
  exportSuccessDetail,
  formatBytes,
  formatExt,
  formatNoun,
  initialExportFormat,
  joinDistinct,
  nextFormat,
  openingExportFormat,
  phaseFocusTarget,
  previewScale,
  sheetConfigForFormat,
  sheetItemsOptionsForFormat,
  shareTitle,
  zipEntryExtension,
  zipEntryNames,
  type ExportFormat,
  type ExportSpecInput,
  type PreviewBox,
} from './exportDialogModel';

const STAMP = '20260911-1200';

function design(name: string): LabelData {
  return {
    name,
    templateId: null,
    size: { widthMm: 60, heightMm: 30, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  };
}

function product(name: string): Product {
  return { id: name, name } as Product;
}

const BASE_SPEC: ExportSpecInput = {
  format: 'sheet',
  itemCount: 24,
  labelSize: { widthMm: 60, heightMm: 30 },
  mixedSizes: false,
  sheet: {
    pageName: 'A4',
    orientation: 'portrait',
    widthMm: 210,
    heightMm: 297,
    columns: 3,
    rows: 9,
    perPage: 27,
    pageCount: 1,
  },
  labelPrinter: null,
  pixels: { width: 709, height: 354 },
  art: null,
  dpi: 300,
  zipItemFormat: 'image',
  transparent: false,
  project: { designs: 6, products: 12 },
};

describe('export formats', () => {
  it('groups every format exactly once', () => {
    const all = FORMAT_GROUPS.flatMap((group) => group.formats);
    expect(new Set(all).size).toBe(all.length);
    expect([...all].sort()).toEqual(
      ['json', 'png', 'roll', 'sheet', 'social', 'svg', 'tags', 'zip'].sort(),
    );
    expect(FORMAT_GROUPS.map((group) => group.title)).toEqual(['Print', 'Digital', 'Data']);
  });

  it('moves through the rail with arrow keys and wraps', () => {
    expect(nextFormat('sheet', 'ArrowDown')).toBe('roll');
    expect(nextFormat('roll', 'ArrowDown')).toBe('tags');
    expect(nextFormat('json', 'ArrowDown')).toBe('sheet');
    expect(nextFormat('sheet', 'ArrowUp')).toBe('json');
    expect(nextFormat('svg', 'ArrowRight')).toBe('zip');
    expect(nextFormat('png', 'Home')).toBe('sheet');
    expect(nextFormat('png', 'End')).toBe('json');
    expect(nextFormat('png', 'Enter')).toBeNull();
  });

  it('names image formats after the chosen raster format', () => {
    expect(formatExt('png', 'jpeg')).toBe('JPEG');
    expect(formatExt('social', 'webp')).toBe('WebP');
    expect(formatExt('png', 'png')).toBe('PNG');
    expect(formatExt('zip', 'jpeg')).toBe('ZIP');
    expect(formatExt('sheet', 'webp')).toBe('PDF');
    expect(formatNoun('png', 'jpeg')).toBe('JPEG image');
    expect(formatNoun('png', 'webp')).toBe('WebP image');
    expect(formatNoun('social', 'jpeg')).toBe('Social image');
    expect(formatNoun('zip', 'webp')).toBe('ZIP archive');
  });
});

describe('phaseFocusTarget', () => {
  it('moves focus to Done when an export or print finishes', () => {
    expect(phaseFocusTarget('working', 'done')).toBe('done');
  });

  it('returns focus to the chosen format after Export another', () => {
    // The button that had focus is gone with the success screen.
    expect(phaseFocusTarget('done', 'idle')).toBe('format');
  });

  it('leaves focus where it is otherwise', () => {
    expect(phaseFocusTarget('idle', 'idle')).toBeNull();
    expect(phaseFocusTarget('done', 'done')).toBeNull();
    expect(phaseFocusTarget('idle', 'working')).toBeNull();
    // Stop and a failed export keep the footer button that had focus.
    expect(phaseFocusTarget('working', 'idle')).toBeNull();
  });
});

describe('alignmentFileName', () => {
  it('names the test page after the project', () => {
    expect(alignmentFileName('Weekly Offers!', STAMP)).toBe(
      `weekly-offers-alignment-test-${STAMP}.pdf`,
    );
    expect(alignmentFileName('', STAMP)).toBe(`retail-campaign-alignment-test-${STAMP}.pdf`);
  });
});

describe('initialExportFormat', () => {
  it('opens tags on the print sheet and ads on the image export', () => {
    expect(initialExportFormat(false)).toBe('sheet');
    expect(initialExportFormat(true)).toBe('png');
  });

  it('opens a PDF print format when the user asked to print', () => {
    expect(initialExportFormat(false, 'print')).toBe('sheet');
    expect(initialExportFormat(true, 'print')).toBe('tags');
  });
});

describe('defaultExportFormat', () => {
  const sized = (sizeId: string | null, templateId: string | null = null) => ({
    ...design('Tag'),
    templateId,
    size: { widthMm: 62, heightMm: 29, sizeId },
  });

  it('opens roll-sized designs on the label printer', () => {
    expect(defaultExportFormat(sized('roll-dk-11209'))).toBe('roll');
    expect(defaultExportFormat(sized('roll-dymo-30252'))).toBe('roll');
  });

  it('keeps ads on an image and everything else on a sheet', () => {
    expect(defaultExportFormat(sized(null, 'grocery-hero-ad:default'))).toBe('png');
    expect(defaultExportFormat(sized('shelf-60x30'))).toBe('sheet');
    expect(defaultExportFormat(null)).toBe('sheet');
  });

  it('prints every PDF format and nothing else', () => {
    expect([...PRINTABLE_FORMATS]).toEqual(['sheet', 'roll', 'tags']);
  });

  it('sends a print request to a PDF format without leaving the roll', () => {
    expect(openingExportFormat(sized('roll-dk-11209'), 'print')).toBe('roll');
    expect(openingExportFormat(sized(null, 'grocery-hero-ad:default'))).toBe('png');
    expect(openingExportFormat(sized(null, 'grocery-hero-ad:default'), 'print')).toBe('tags');
    expect(openingExportFormat(sized('shelf-60x30'), 'print')).toBe('sheet');
  });
});

describe('exportFileName', () => {
  const name = (format: ExportFormat, digitalSizeId?: string) =>
    exportFileName({
      format,
      projectName: 'Weekly Offers!',
      stamp: STAMP,
      digitalSizeId,
    });

  it('names each format the way the download is saved', () => {
    expect(name('sheet')).toBe(`weekly-offers-sheet-${STAMP}.pdf`);
    expect(name('tags')).toBe(`weekly-offers-designs-${STAMP}.pdf`);
    expect(name('roll')).toBe(`weekly-offers-labels-${STAMP}.pdf`);
    expect(name('png')).toBe(`weekly-offers-design-${STAMP}.png`);
    expect(name('svg')).toBe(`weekly-offers-design-${STAMP}.svg`);
    expect(name('zip')).toBe(`weekly-offers-tags-${STAMP}.zip`);
    expect(name('json')).toBe(`weekly-offers-project-${STAMP}.json`);
    expect(name('social', 'ig-story')).toBe(`weekly-offers-ig-story-${STAMP}.png`);
  });

  it("gives image downloads the raster format's extension", () => {
    const image = (format: ExportFormat, raster: 'png' | 'jpeg' | 'webp') =>
      exportFileName({
        format,
        projectName: 'Weekly Offers!',
        stamp: STAMP,
        digitalSizeId: 'ig-story',
        raster,
      });
    expect(image('png', 'jpeg')).toBe(`weekly-offers-design-${STAMP}.jpg`);
    expect(image('png', 'webp')).toBe(`weekly-offers-design-${STAMP}.webp`);
    expect(image('social', 'jpeg')).toBe(`weekly-offers-ig-story-${STAMP}.jpg`);
    expect(image('social', 'webp')).toBe(`weekly-offers-ig-story-${STAMP}.webp`);
    expect(image('zip', 'jpeg')).toBe(`weekly-offers-tags-${STAMP}.zip`);
    expect(image('svg', 'webp')).toBe(`weekly-offers-design-${STAMP}.svg`);
    expect(image('sheet', 'jpeg')).toBe(`weekly-offers-sheet-${STAMP}.pdf`);
  });

  it('falls back to a readable base for an empty project name', () => {
    expect(exportFileName({ format: 'sheet', projectName: '  ', stamp: STAMP })).toBe(
      `retail-campaign-sheet-${STAMP}.pdf`,
    );
  });
});

describe('zipEntryNames', () => {
  it('uses product names, falls back to the design and never repeats', () => {
    expect(
      zipEntryNames(
        [
          { data: design('Shelf tag'), product: product('Fresh Milk 1L') },
          { data: design('Shelf tag'), product: product('Fresh Milk 1L') },
          { data: design('Weekend Promo'), product: null },
        ],
        'png',
      ),
    ).toEqual(['fresh-milk-1l.png', 'fresh-milk-1l-2.png', 'weekend-promo.png']);
  });

  it('names a file after the design when the product name is blank', () => {
    const items = [
      { data: design('Shelf tag'), product: product('') },
      { data: design('Shelf tag'), product: product('   ') },
      { data: design('Promo'), product: product('—') },
      { data: design('Promo'), product: product('حليب طازج') },
      { data: design('Promo'), product: null },
    ];
    expect(zipEntryNames(items, 'png')).toEqual([
      'shelf-tag.png',
      'shelf-tag-2.png',
      'promo.png',
      'حليب-طازج.png',
      'promo-2.png',
    ]);
    expect(designNamedEntryCount(items)).toBe(4);
    expect(designNamedEntryCount(items.slice(3, 4))).toBe(0);
  });

  it('says how many designs lose characters in a PDF', () => {
    expect(droppedCharactersNotice(0)).toBeNull();
    expect(droppedCharactersNotice(1)?.title).toBe('1 design has characters PDF fonts can’t print');
    expect(droppedCharactersNotice(3)?.title).toBe(
      '3 designs have characters PDF fonts can’t print',
    );
    expect(droppedCharactersNotice(1)?.detail).toContain('left out of the PDF');
  });

  it('words the design-name note for one file or several', () => {
    expect(designNamedNotice(0)).toBeNull();
    expect(designNamedNotice(1)).toEqual({
      title: '1 file is named after its design',
      detail: 'Its design has no named product bound, so the design name is used instead.',
    });
    expect(designNamedNotice(4)).toEqual({
      title: '4 files are named after their designs',
      detail: 'Their designs have no named product bound, so the design names are used instead.',
    });
  });

  it('follows the file type chosen for the archive', () => {
    expect(zipEntryExtension('image', 'png')).toBe('png');
    expect(zipEntryExtension('image', 'jpeg')).toBe('jpg');
    expect(zipEntryExtension('image', 'webp')).toBe('webp');
    expect(zipEntryExtension('pdf', 'jpeg')).toBe('pdf');
    const items = [
      { data: design('Shelf tag'), product: product('Fresh Milk 1L') },
      { data: design('Shelf tag'), product: product('Fresh Milk 1L') },
    ];
    expect(zipEntryNames(items, zipEntryExtension('image', 'jpeg'))).toEqual([
      'fresh-milk-1l.jpg',
      'fresh-milk-1l-2.jpg',
    ]);
    expect(zipEntryNames(items, zipEntryExtension('image', 'webp'))).toEqual([
      'fresh-milk-1l.webp',
      'fresh-milk-1l-2.webp',
    ]);
  });

  it('never names an entry after a Windows device', () => {
    expect(
      zipEntryNames(
        [
          { data: design('Shelf tag'), product: product('AUX') },
          { data: design('Con'), product: null },
          { data: design('Shelf tag'), product: product('PRN') },
        ],
        'png',
      ),
    ).toEqual(['aux-file.png', 'con-file.png', 'prn-file.png']);
  });
});

describe('joinDistinct', () => {
  it('skips blanks and case-insensitive repeats', () => {
    expect(joinDistinct(['Basmati Rice 1kg', 'basmati rice 1kg'])).toBe('Basmati Rice 1kg');
    expect(joinDistinct(['Shelf tag', undefined, ' ', 'Fresh Milk'])).toBe(
      'Shelf tag · Fresh Milk',
    );
    expect(joinDistinct([])).toBe('');
  });
});

describe('formatBytes', () => {
  it('formats sizes compactly', () => {
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(1536)).toBe('1.5 KB');
    expect(formatBytes(150 * 1024)).toBe('150 KB');
    expect(formatBytes(5.5 * 1024 * 1024)).toBe('5.5 MB');
    expect(formatBytes(-1)).toBe('');
  });
});

describe('copy and share helpers', () => {
  it('offers Copy image only for the single-image formats', () => {
    const copyable = (Object.keys(FORMATS) as ExportFormat[]).filter(copiesAsImage);
    expect(copyable).toEqual(['png', 'social']);
  });

  it('titles a single design after its product, else its design name', () => {
    expect(
      shareTitle({
        format: 'png',
        projectName: 'Summer sale',
        designName: 'Shelf tag',
        productName: 'Olive oil 1L',
      }),
    ).toBe('Olive oil 1L · Summer sale');
    expect(
      shareTitle({
        format: 'social',
        projectName: 'Summer sale',
        designName: 'Story ad',
        productName: null,
      }),
    ).toBe('Story ad · Summer sale');
    expect(
      shareTitle({
        format: 'svg',
        projectName: 'Summer sale',
        designName: 'summer sale',
      }),
    ).toBe('summer sale');
  });

  it('titles batches and backups after the project', () => {
    for (const format of ['sheet', 'tags', 'zip', 'json'] as const)
      expect(
        shareTitle({
          format,
          projectName: 'Summer sale',
          designName: 'Shelf tag',
          productName: 'Olive oil 1L',
        }),
      ).toBe('Summer sale');
    expect(shareTitle({ format: 'sheet', projectName: '  ' })).toBe('Retail campaign');
  });

  it('explains a failed copy or share without blaming the export', () => {
    const copy = describeExportError('The browser didn’t allow copying.', 'copy');
    expect(copy.title).toBe('The image wasn’t copied');
    expect(copy.detail).toBe('The browser didn’t allow copying.');
    expect(copy.hint).toContain('download the image');
    expect(
      describeExportError('Copying images needs a secure (https) page.', 'copy').hint,
    ).toContain('https');

    const share = describeExportError('Sharing didn’t work.', 'share');
    expect(share.title).toBe('Sharing didn’t work');
    expect(share.hint).toContain('share it from your downloads');
  });
});

describe('describeExportError', () => {
  it('explains a blocked print window', () => {
    const info = describeExportError('Your browser blocked the print window.', 'print');
    expect(info.title).toBe('Printing didn’t start');
    expect(info.hint).toContain('Allow pop-ups');
  });

  it('turns a stale-deploy chunk failure into plain English', async () => {
    const { CHUNK_LOAD_MESSAGE } = await import('../../lib/chunkLoad');
    const info = describeExportError(CHUNK_LOAD_MESSAGE, 'download');
    // Never the browser's own "…/jszip-a1b2c3.js" wording.
    expect(info.detail).not.toMatch(/\.js\b|dynamically imported/);
    expect(info.hint).toContain('Reload the page');
  });

  it('maps common failures to a next step', () => {
    expect(describeExportError('The PDF print preview timed out.', 'print').hint).toContain(
      'Big sheets',
    );
    expect(describeExportError('There are no designs to export.', 'download').hint).toContain(
      'Which designs',
    );
    expect(
      describeExportError('The label could not be rendered as an image for PNG export', 'download')
        .hint,
    ).toContain('lower resolution');
    expect(describeExportError('This browser can’t save WebP images.', 'download').hint).toContain(
      'Choose PNG',
    );
  });

  it('never tells a failed PNG to choose PNG', () => {
    const png = describeExportError('PNG encoding failed', 'download').hint;
    expect(png).not.toContain('Choose PNG');
    expect(png).toContain('lower resolution');
    for (const format of ['JPEG', 'WebP'])
      expect(describeExportError(`${format} encoding failed`, 'download').hint).toContain(
        'Choose PNG',
      );
  });

  it('keeps the original message and a safe default', () => {
    const info = describeExportError('Disk full', 'download');
    expect(info.title).toBe('Export didn’t finish');
    expect(info.detail).toBe('Disk full');
    expect(info.hint).toContain('Nothing was downloaded');
    expect(describeExportError('  ', 'download').detail).toBe('Something went wrong.');
    expect(describeExportError('Bad file', 'import').title).toBe('That file couldn’t be imported');
  });
});

describe('exportSuccessDetail', () => {
  const detail = (input: Partial<ExportSpecInput>) =>
    exportSuccessDetail({ ...BASE_SPEC, ...input });

  it('gives each format a line that reads without the fact labels', () => {
    expect(detail({})).toBe('1 page · A4 portrait · 210 × 297 mm');
    expect(
      detail({
        format: 'roll',
        labelPrinter: {
          printer: 'Brother QL',
          roll: 'DK-11209 · Small address labels · 62 × 29 mm',
          page: '62 × 29 mm',
          placement: 'Actual size',
        },
      }),
    ).toBe('24 labels · Brother QL');
    expect(detail({ format: 'tags' })).toBe('24 pages · 60 × 30 mm');
    expect(detail({ format: 'png' })).toBe('709 × 354 px · 300 dpi');
    expect(
      detail({
        format: 'social',
        pixels: { width: 1080, height: 1920 },
        art: { width: 1080, height: 540 },
      }),
    ).toBe('1080 × 1920 px · Artwork centered');
    expect(detail({ format: 'svg' })).toBe('60 × 30 mm · Fonts embedded');
    expect(detail({ format: 'json' })).toBe(
      '6 designs · 12 products · Sheet setup and settings included',
    );
  });

  it("describes a ZIP's files, never how they are named", () => {
    expect(detail({ format: 'zip' })).toBe('24 PNGs inside · 709 × 354 px · 300 dpi');
    expect(detail({ format: 'zip', zipItemFormat: 'pdf' })).toBe(
      '24 PDFs inside · One page each at trim size',
    );
    expect(detail({ format: 'zip' })).not.toContain('Product, else design');
  });

  it("leaves out facts that aren't known", () => {
    expect(detail({ sheet: null })).toBe('');
    expect(detail({ sheet: { ...BASE_SPEC.sheet!, fits: false } })).toBe(
      'A4 portrait · 210 × 297 mm',
    );
    expect(detail({ format: 'png', pixels: null })).toBe('300 dpi');
  });
});

describe('exportSpecRows', () => {
  const values = (input: Partial<ExportSpecInput>) =>
    Object.fromEntries(
      exportSpecRows({ ...BASE_SPEC, ...input }).map((row) => [row.label, row.value]),
    );

  it('describes a print sheet precisely', () => {
    expect(values({})).toEqual({
      Files: '1 PDF',
      Pages: '1 page',
      Paper: 'A4 portrait · 210 × 297 mm',
      Layout: '3 × 9 · 27 per page',
      Designs: '24 designs · 60 × 30 mm',
    });
    expect(values({ mixedSizes: true }).Designs).toBe('24 designs · mixed sizes');
    expect(values({ itemCount: 1 }).Designs).toBe('1 design · 60 × 30 mm');
  });

  it("counts a sheet's designs, not the copies that repeat them", () => {
    const rows = values({
      itemCount: 33,
      designCount: 11,
      copies: { perDesign: 3, productsWithCopies: 0 },
    });
    expect(rows.Designs).toBe('11 designs · 60 × 30 mm');
    expect(rows.Copies).toBe('3 of each design · 33 labels');
    expect(values({ itemCount: 1, designCount: 1 }).Designs).toBe('1 design · 60 × 30 mm');
  });

  it('shows print copies only when a sheet or page run repeats tags', () => {
    const copies = (
      perDesign: number,
      productsWithCopies: number,
      format: ExportFormat = 'sheet',
    ) => values({ format, copies: { perDesign, productsWithCopies } }).Copies;

    expect(values({ copies: null })).not.toHaveProperty('Copies');
    expect(copies(1, 0)).toBeUndefined();
    // Only the sheet has no other fact that gives the total.
    expect(copies(3, 0)).toBe('3 of each design · 24 labels');
    expect(copies(1, 1)).toBe('1 product sets its own · default 1 · 24 labels');
    expect(copies(3, 0, 'roll')).toBe('3 of each design');
    expect(copies(2, 5, 'tags')).toBe('5 products set their own · default 2');
    expect(copies(2, 5, 'zip')).toBeUndefined();
    expect(copies(2, 5, 'png')).toBeUndefined();
    expect(values({ format: 'tags', itemCount: 9 }).Pages).toBe('9 pages');
  });

  it('adds the start label and printer nudge only when they are set', () => {
    const sheet = BASE_SPEC.sheet!;
    expect(
      values({
        sheet: { ...sheet, startSlot: 0, printOffsetMm: { x: 0, y: 0 } },
      }),
    ).toEqual(values({}));
    const rows = exportSpecRows({
      ...BASE_SPEC,
      sheet: { ...sheet, startSlot: 6, printOffsetMm: { x: 1.5, y: -0.5 } },
    });
    expect(rows.slice(-2)).toEqual([
      { label: 'Starts at', value: 'Label 7 of 27' },
      { label: 'Printer nudge', value: '1.5 mm right, 0.5 mm up' },
    ]);
    expect(rows.slice(1, 3).map((row) => row.label)).toEqual(['Pages', 'Paper']);
  });

  it("gives a sheet that doesn't fit no layout or page count", () => {
    const sheet = BASE_SPEC.sheet!;
    const rows = values({
      sheet: { ...sheet, fits: false, pageCount: 6, startSlot: 2 },
    });
    expect(rows.Layout).toBe('Doesn’t fit the page');
    expect(rows.Pages).toBe('—');
    expect(rows.Paper).toBe('A4 portrait · 210 × 297 mm');
    expect(rows).not.toHaveProperty('Starts at');
    expect(values({ sheet: { ...sheet, fits: true } })).toEqual(values({}));
    expect(values({ sheet: null })).toMatchObject({ Pages: '—', Layout: '—' });
  });

  it('gives pixel sizes for images', () => {
    expect(values({ format: 'png', transparent: true })).toEqual({
      Files: '1 PNG',
      Pixels: '709 × 354 px',
      Resolution: '300 dpi',
      'Print size': '60 × 30 mm',
      Quality: 'Lossless',
      Background: 'Transparent',
    });
    expect(values({ format: 'png' }).Background).toBe('Design fill');
    expect(
      values({
        format: 'social',
        pixels: { width: 1080, height: 1080 },
        art: { width: 1080, height: 540 },
      }).Artwork,
    ).toBe('1080 × 540 px, centered');
  });

  it('describes JPEG and WebP images with their quality', () => {
    expect(
      values({
        format: 'png',
        raster: 'jpeg',
        quality: 0.8,
        transparent: true,
      }),
    ).toEqual({
      Files: '1 JPEG',
      Pixels: '709 × 354 px',
      Resolution: '300 dpi',
      'Print size': '60 × 30 mm',
      Quality: '80%',
      Background: 'Design fill on white',
    });
    expect(values({ format: 'png', raster: 'jpeg' }).Quality).toBe('92%');
    const webp = values({
      format: 'social',
      raster: 'webp',
      quality: 0.9,
      transparent: true,
      pixels: { width: 1080, height: 1080 },
      art: { width: 1080, height: 540 },
    });
    expect(webp.Files).toBe('1 WebP');
    expect(webp.Quality).toBe('90%');
    expect(webp.Background).toBe('Transparent');
    const social = exportSpecRows({
      ...BASE_SPEC,
      format: 'social',
      raster: 'jpeg',
    });
    expect(social.slice(1, 3).map((row) => row.label)).toEqual(['Canvas', 'Artwork']);
    expect(
      exportSpecRows({ ...BASE_SPEC, format: 'png', raster: 'webp' })
        .slice(1, 3)
        .map((row) => row.label),
    ).toEqual(['Pixels', 'Resolution']);
  });

  it('counts the files inside a ZIP', () => {
    expect(values({ format: 'zip' }).Files).toBe('1 ZIP · 24 PNGs inside');
    expect(values({ format: 'zip', itemCount: 1 }).Files).toBe('1 ZIP · 1 PNG inside');
    expect(values({ format: 'zip', zipItemFormat: 'pdf' })['Each file']).toBe(
      'One page at trim size',
    );
    expect(values({ format: 'zip', zipItemFormat: 'pdf' }).Quality).toBe(undefined);
    expect(values({ format: 'zip', zipItemFormat: 'pdf' }).Files).toBe('1 ZIP · 24 PDFs inside');
    const jpegs = values({ format: 'zip', raster: 'jpeg', quality: 0.85 });
    expect(jpegs.Files).toBe('1 ZIP · 24 JPEGs inside');
    expect(jpegs.Quality).toBe('85%');
    expect(values({ format: 'zip', raster: 'webp', itemCount: 1 }).Files).toBe(
      '1 ZIP · 1 WebP inside',
    );
    expect(values({ format: 'zip' }).Quality).toBe('Lossless');
    expect(values({ format: 'zip', mixedSizes: true })['Each file']).toBe('Varies · 300 dpi');
  });

  it('says whether ZIP images keep their background, like a single image', () => {
    const background = (input: Partial<ExportSpecInput>) =>
      values({ format: 'zip', ...input }).Background;
    expect(background({})).toBe('Design fill');
    expect(background({ transparent: true })).toBe('Transparent');
    expect(background({ transparent: true, raster: 'webp' })).toBe('Transparent');
    expect(background({ transparent: true, raster: 'jpeg' })).toBe('Design fill on white');
    expect(background({ zipItemFormat: 'pdf' })).toBeUndefined();
    for (const transparent of [false, true])
      expect(background({ transparent })).toBe(values({ format: 'png', transparent }).Background);
  });

  it('lists the printer, roll and placement for a label printer', () => {
    expect(
      values({
        format: 'roll',
        labelPrinter: {
          printer: 'Brother QL',
          roll: 'DK-11209 · Small address labels · 62 × 29 mm',
          page: '62 × 29 mm',
          placement: 'Actual size',
        },
      }),
    ).toEqual({
      Files: '1 PDF',
      Labels: '24 labels',
      Printer: 'Brother QL',
      Roll: 'DK-11209 · Small address labels · 62 × 29 mm',
      'Page size': '62 × 29 mm',
      Placement: 'Actual size',
    });
  });

  it("counts a product's own print copies among the labels on the roll", () => {
    const rows = values({
      format: 'roll',
      labelPrinter: {
        printer: 'Brother QL',
        roll: 'DK-11209 · Small address labels · 62 × 29 mm',
        page: '62 × 29 mm',
        placement: 'Actual size',
      },
      itemCount: 32,
      copies: { perDesign: 2, productsWithCopies: 1 },
    });
    expect(rows.Labels).toBe('32 labels');
    expect(rows.Copies).toBe('1 product sets its own · default 2');
  });

  it('tiles a roll and a sheet by print copies, but never a ZIP', () => {
    const sheet = { copiesPerProduct: 4 } as SheetConfig;
    expect(sheetConfigForFormat('roll', sheet)).toBe(sheet);
    expect(sheetConfigForFormat('tags', sheet)).toBe(sheet);
    expect(sheetConfigForFormat('zip', sheet).copiesPerProduct).toBe(1);
    expect(sheetItemsOptionsForFormat('roll').productCopies).toBe(true);
    expect(sheetItemsOptionsForFormat('zip').productCopies).toBe(false);
  });

  it('summarizes pages and project contents', () => {
    expect(values({ format: 'tags' }).Pages).toBe('24 pages');
    expect(values({ format: 'tags', mixedSizes: true })['Trim size']).toBe(
      'Each design’s own size',
    );
    expect(values({ format: 'json' }).Contains).toBe('6 designs · 12 products');
  });
});

describe('previewScale', () => {
  /** Every design size the dialog can be asked to draw into a thumbnail. */
  const SIZES: Array<[string, number, number]> = [
    ['A4 portrait', 210, 297],
    ['A4 landscape', 297, 210],
    ['A5 portrait', 148, 210],
    ['shelf label', 60, 30],
  ];

  const drawn = (widthMm: number, heightMm: number, box: PreviewBox) => {
    const scale = previewScale(widthMm, heightMm, box);
    return {
      scale,
      width: widthMm * MM_TO_PX * scale,
      height: heightMm * MM_TO_PX * scale,
    };
  };

  it.each(SIZES)('draws a whole %s inside both thumbnails', (_, w, h) => {
    for (const box of [ZIP_THUMB_BOX, PROJECT_THUMB_BOX]) {
      const fit = drawn(w, h, box);
      expect(fit.width).toBeLessThanOrEqual(box.width + 1e-9);
      expect(fit.height).toBeLessThanOrEqual(box.height + 1e-9);
      // One side has to touch the box, or the thumbnail is needlessly small.
      expect(Math.max(fit.width / box.width, fit.height / box.height)).toBeCloseTo(1, 6);
    }
  });

  it("scales page-sized designs past the sheet zoom control's floor", () => {
    expect(previewScale(210, 297, ZIP_THUMB_BOX)).toBeCloseTo(0.0677, 4);
    expect(previewScale(210, 297, PROJECT_THUMB_BOX)).toBeCloseTo(0.0535, 4);
    expect(previewScale(148, 210, ZIP_THUMB_BOX)).toBeCloseTo(0.0958, 4);
    expect(previewScale(297, 210, PROJECT_THUMB_BOX)).toBeCloseTo(0.0748, 4);
    for (const box of [ZIP_THUMB_BOX, PROJECT_THUMB_BOX])
      expect(previewScale(210, 297, box)).toBeLessThan(MIN_ZOOM);
  });

  it('caps small designs instead of blowing them up to fill the box', () => {
    expect(previewScale(60, 30, ZIP_THUMB_BOX)).toBeCloseTo(0.4939, 4);
    expect(previewScale(4, 4, ZIP_THUMB_BOX)).toBe(ZIP_THUMB_BOX.max);
    expect(previewScale(4, 4, PROJECT_THUMB_BOX)).toBe(PROJECT_THUMB_BOX.max);
  });

  it('falls back to 1 before a box has been measured', () => {
    expect(previewScale(210, 297, { width: 0, height: 0, max: 1 })).toBe(1);
    expect(previewScale(0, 297, ZIP_THUMB_BOX)).toBe(1);
  });
});
