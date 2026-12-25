/** The till's on-screen number pad: what each key does to the text typed so far. */
export type PadDigit = '0' | '1' | '2' | '3' | '4' | '5' | '6' | '7' | '8' | '9';
export type PadKey = PadDigit | '.' | 'back';

/** Whether the cashier keeps the number pad on screen. */
export const KEYPAD_MODES = ['shown', 'hidden'] as const;

/** The longest number the pad types. */
const MAX_LENGTH = 9;

export function pressPad(text: string, key: PadKey, decimals: number): string {
  if (key === 'back') return text.slice(0, -1);
  if (key === '.') {
    return decimals <= 0 || text.includes('.') ? text : `${text || '0'}.`;
  }
  const fraction = text.split('.')[1];
  if (fraction !== undefined && fraction.length >= decimals) return text;
  if (text.length >= MAX_LENGTH) return text;
  return text === '0' ? key : text + key;
}
