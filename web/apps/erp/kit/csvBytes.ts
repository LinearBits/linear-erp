export type CsvEncoding = 'utf-8' | 'utf-16le' | 'utf-16be' | 'windows-1256' | 'windows-1252';

const ARABIC_LETTER = /[\u0621-\u064A]/;
const LATIN_LETTER = /[A-Za-z]/;

/**
 * Excel's plain "CSV" export uses the Windows code page of the machine, so a
 * file that is not valid UTF-8 is read as Arabic (1256) when that yields
 * Arabic words, and as Western European (1252) otherwise.
 */
export function decodeCsvBytes(buffer: ArrayBuffer): {
  text: string;
  encoding: CsvEncoding;
} {
  const bytes = new Uint8Array(buffer);
  const decode = (encoding: CsvEncoding, fatal = false) =>
    new TextDecoder(encoding, { fatal }).decode(bytes);
  if (bytes[0] === 0xff && bytes[1] === 0xfe) {
    return { text: decode('utf-16le'), encoding: 'utf-16le' };
  }
  if (bytes[0] === 0xfe && bytes[1] === 0xff) {
    return { text: decode('utf-16be'), encoding: 'utf-16be' };
  }
  try {
    return { text: decode('utf-8', true), encoding: 'utf-8' };
  } catch {
    const utf8 = decode('utf-8');
    const invalid = utf8.split('\uFFFD').length - 1;
    // eslint-disable-next-line no-control-regex -- drops ASCII, NUL included, to count the multi-byte letters.
    const valid = utf8.replace(/[\x00-\x7F\uFFFD]/g, '').length;
    if (valid > invalid) return { text: utf8, encoding: 'utf-8' };
  }
  const arabic = decode('windows-1256');
  let arabicPairs = 0;
  let mixedPairs = 0;
  for (let i = 1; i < arabic.length; i += 1) {
    const pair = [arabic[i - 1], arabic[i]];
    const arabicCount = pair.filter((ch) => ARABIC_LETTER.test(ch!)).length;
    if (arabicCount === 2) arabicPairs += 1;
    else if (arabicCount === 1 && pair.some((ch) => LATIN_LETTER.test(ch!))) {
      mixedPairs += 1;
    }
  }
  return arabicPairs > mixedPairs
    ? { text: arabic, encoding: 'windows-1256' }
    : { text: decode('windows-1252'), encoding: 'windows-1252' };
}

/** A chosen CSV file as text, whatever code page it was saved in. */
export async function readCsvFile(file: File): Promise<string> {
  return decodeCsvBytes(await file.arrayBuffer()).text;
}
