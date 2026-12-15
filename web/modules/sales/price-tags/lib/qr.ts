import QRCode from 'qrcode';

export interface QrMatrix {
  size: number;
  data: Uint8Array;
  isDark(row: number, col: number): boolean;
}

export interface QrResult {
  matrix: QrMatrix | null;
  error: string | null;
}

export function encodeQr(value: string, ecLevel: 'L' | 'M' | 'Q' | 'H'): QrResult {
  if (value.length === 0) {
    return { matrix: null, error: 'QR code value is empty.' };
  }
  try {
    const created = QRCode.create(value, { errorCorrectionLevel: ecLevel });
    const { size, data } = created.modules;
    return {
      matrix: {
        size,
        data,
        isDark(row: number, col: number): boolean {
          return data[row * size + col] !== 0;
        },
      },
      error: null,
    };
  } catch (err) {
    return {
      matrix: null,
      error: err instanceof Error ? err.message : 'Could not encode QR code.',
    };
  }
}

export function qrModuleRects(
  matrix: QrMatrix,
  frameWidthMm: number,
  frameHeightMm: number,
  marginModules: number,
): Array<{ xMm: number; yMm: number; wMm: number; hMm: number }> {
  const totalModules = matrix.size + 2 * marginModules;
  const sideMm = Math.min(frameWidthMm, frameHeightMm);
  const moduleMm = sideMm / totalModules;
  const originX = (frameWidthMm - sideMm) / 2 + marginModules * moduleMm;
  const originY = (frameHeightMm - sideMm) / 2 + marginModules * moduleMm;
  const rects: Array<{ xMm: number; yMm: number; wMm: number; hMm: number }> = [];
  for (let row = 0; row < matrix.size; row++) {
    let col = 0;
    while (col < matrix.size) {
      if (!matrix.isDark(row, col)) {
        col++;
        continue;
      }
      let runEnd = col + 1;
      while (runEnd < matrix.size && matrix.isDark(row, runEnd)) runEnd++;
      rects.push({
        xMm: originX + col * moduleMm,
        yMm: originY + row * moduleMm,
        wMm: (runEnd - col) * moduleMm,
        hMm: moduleMm,
      });
      col = runEnd;
    }
  }
  return rects;
}

export const QR_EC_OPTIONS: ReadonlyArray<{
  id: 'L' | 'M' | 'Q' | 'H';
  name: string;
  hint: string;
}> = [
  {
    id: 'L',
    name: 'Low (7%)',
    hint: 'Smallest code; fine for clean indoor labels.',
  },
  { id: 'M', name: 'Medium (15%)', hint: 'Good default for shelf labels.' },
  {
    id: 'Q',
    name: 'Quartile (25%)',
    hint: 'Survives moderate smudging and glare.',
  },
  {
    id: 'H',
    name: 'High (30%)',
    hint: 'Densest code; scans even when partly damaged.',
  },
];
