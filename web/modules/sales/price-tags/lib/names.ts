/** Names people type and read in lists: projects, designs and products. */
const MAX_LENGTH = 120;

export function cleanName(name: string): string {
  return name.replace(/\s+/g, ' ').trim().slice(0, MAX_LENGTH);
}

/** "Promo" → "Promo copy", then "Promo copy 2", "Promo copy 3"… */
export function duplicateName(name: string, existingNames: Iterable<string>): string {
  const base = cleanName(name).replace(/ copy(?: \d+)?$/i, '');
  const taken = new Set([...existingNames].map((entry) => cleanName(entry).toLowerCase()));
  const first = `${base || 'Untitled'} copy`;
  if (!taken.has(first.toLowerCase())) return first;
  for (let n = 2; ; n += 1) {
    const candidate = `${first} ${n}`;
    if (!taken.has(candidate.toLowerCase())) return candidate;
  }
}
