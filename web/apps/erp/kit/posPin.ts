/** 4 to 8 digits, the rule the server sets every POS PIN under. */
export function posPinProblem(pin: string, again: string): string {
  if (!/^\d{4,8}$/.test(pin)) return 'Use 4 to 8 digits.';
  if (pin !== again) return 'The two PINs differ.';
  return '';
}

/** What a PIN field keeps of what was typed. */
export function pinDigits(typed: string): string {
  return typed.replace(/\D/g, '').slice(0, 8);
}
