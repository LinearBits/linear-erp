type FrontValue = string | number | boolean | readonly string[];
export type FrontMatter = Readonly<Record<string, FrontValue>>;

function unquote(value: string): string {
  const v = value.trim();
  if (
    v.length >= 2 &&
    ((v.startsWith('"') && v.endsWith('"')) || (v.startsWith("'") && v.endsWith("'")))
  )
    return v.slice(1, -1);
  return v;
}

function frontValue(raw: string): FrontValue {
  const value = raw.trim();
  if (value.startsWith('[') && value.endsWith(']')) {
    return value.slice(1, -1).split(',').map(unquote).filter(Boolean);
  }
  if (value === 'true') return true;
  if (value === 'false') return false;
  if (/^-?\d+(?:\.\d+)?$/.test(value)) return Number(value);
  return unquote(value);
}

/** Splits `---` front matter (flat `key: value` YAML) from the body. */
export function splitFrontMatter(source: string): { data: FrontMatter; body: string } {
  const text = source.replace(/\r\n?/g, '\n');
  const match = /^---\n([\s\S]*?)\n---[ \t]*(?:\n|$)/.exec(text);
  if (!match) return { data: {}, body: text };
  const data: Record<string, FrontValue> = {};
  for (const line of (match[1] ?? '').split('\n')) {
    const pair = /^([A-Za-z_][\w-]*)\s*:\s*(.*)$/.exec(line);
    if (pair?.[1] && pair[2] !== undefined && pair[2].trim() !== '')
      data[pair[1]] = frontValue(pair[2]);
  }
  return { data, body: text.slice(match[0].length) };
}
