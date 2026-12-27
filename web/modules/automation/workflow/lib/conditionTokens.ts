/** Says more than the reader understands. */
export class Unreadable extends Error {}

export type Token =
  | { readonly t: 'name' | 'sign'; readonly v: string }
  | { readonly t: 'number'; readonly v: number }
  | { readonly t: 'text' | 'template'; readonly v: string };

const TOKEN =
  /\s+|(\{\{[\s\S]*?\}\})|("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')|(\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)|([A-Za-z_]\w*)|(&&|\|\||[=!<>]=|[<>!().,[\]-])/y;

function unquote(raw: string): string {
  const body = raw.slice(1, -1);
  try {
    return raw.startsWith('"')
      ? (JSON.parse(raw) as string)
      : (JSON.parse(`"${body.replace(/\\'/g, "'").replace(/"/g, '\\"')}"`) as string);
  } catch {
    // A template keeps its own quotes inside the text it stands in.
    return body;
  }
}

/** A quoted text that holds a template ends after the template, not at a quote inside it. */
const QUOTED_TEMPLATE = /"\{\{[\s\S]*?\}\}"/y;

export function tokensOf(source: string): Token[] {
  const tokens: Token[] = [];
  let at = 0;
  while (at < source.length) {
    QUOTED_TEMPLATE.lastIndex = at;
    const quoted = QUOTED_TEMPLATE.exec(source);
    if (quoted) {
      tokens.push({ t: 'text', v: quoted[0].slice(1, -1) });
      at = QUOTED_TEMPLATE.lastIndex;
      continue;
    }
    TOKEN.lastIndex = at;
    const match = TOKEN.exec(source);
    if (!match) throw new Unreadable();
    at = TOKEN.lastIndex;
    const [, template, text, number, name, sign] = match;
    if (template !== undefined) tokens.push({ t: 'template', v: template });
    else if (text !== undefined) tokens.push({ t: 'text', v: unquote(text) });
    else if (number !== undefined) tokens.push({ t: 'number', v: Number(number) });
    else if (name !== undefined) tokens.push({ t: 'name', v: name });
    else if (sign !== undefined) tokens.push({ t: 'sign', v: sign });
  }
  return tokens;
}
