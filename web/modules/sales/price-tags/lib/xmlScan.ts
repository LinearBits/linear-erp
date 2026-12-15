/**
 * A tiny pull scanner for the XML parts inside an .xlsx workbook.
 *
 * It is deliberately not a DOM: it never builds a tree, never resolves an
 * entity it did not define, and never looks at anything outside the string it
 * was handed, so there is no document type, no external entity and no network
 * fetch to abuse (XXE). A DOCTYPE or an entity declaration is refused outright
 * rather than ignored, because a workbook has no business carrying one.
 */

export class XmlProblem extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'XmlProblem';
  }
}

const DOCTYPE_REFUSED =
  'That workbook carries a document type declaration, which price lists never need. It wasn’t opened.';

export type XmlAttrs = ReadonlyMap<string, string>;

export interface XmlHandlers {
  onOpen?: ((name: string, attrs: XmlAttrs, selfClosing: boolean) => void) | undefined;
  onClose?: ((name: string) => void) | undefined;
  /** Character data, entities already decoded. */
  onText?: ((text: string) => void) | undefined;
}

const NAMED_ENTITIES = new Map<string, string>([
  ['amp', '&'],
  ['lt', '<'],
  ['gt', '>'],
  ['quot', '"'],
  ['apos', "'"],
]);

/** Characters XML 1.0 forbids outright; a name carrying one would break a re-export. */
// eslint-disable-next-line no-control-regex -- XML 1.0 forbids these control characters; finding them is the point.
const ILLEGAL_XML_CHARS = /[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]/g;

/**
 * Decodes the five predefined entities and numeric character references.
 * Anything else is left exactly as written — nothing is ever looked up, so a
 * declared entity cannot expand, recursively or otherwise.
 */
export function decodeXmlText(raw: string): string {
  if (!raw.includes('&')) return raw;
  return raw.replace(/&(#x?[0-9a-fA-F]+|[a-zA-Z][a-zA-Z0-9]*);/g, (match, body: string) => {
    if (body.startsWith('#')) {
      const hex = body[1] === 'x' || body[1] === 'X';
      const digits = hex ? body.slice(2) : body.slice(1);
      const code = Number.parseInt(digits, hex ? 16 : 10);
      if (!Number.isFinite(code) || code < 0 || code > 0x10ffff) return match;
      // Lone surrogates would poison every later string operation.
      if (code >= 0xd800 && code <= 0xdfff) return match;
      try {
        return String.fromCodePoint(code);
      } catch {
        return match;
      }
    }
    return NAMED_ENTITIES.get(body) ?? match;
  });
}

/** Escapes a value for an XML text node or a double-quoted attribute. */
export function escapeXml(value: string): string {
  return value
    .replace(ILLEGAL_XML_CHARS, '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

/** The name without its namespace prefix, so `x:row` and `row` read alike. */
export function localName(name: string): string {
  const colon = name.indexOf(':');
  return colon === -1 ? name : name.slice(colon + 1);
}

/** An attribute by local name, so `r:id` answers to `id`. */
export function attr(attrs: XmlAttrs, name: string): string | undefined {
  const direct = attrs.get(name);
  if (direct !== undefined) return direct;
  for (const [key, value] of attrs) {
    if (localName(key) === name) return value;
  }
  return undefined;
}

const WHITESPACE = new Set([' ', '\t', '\n', '\r']);

/** The index of the `>` that ends a tag, skipping any inside quoted values. */
function tagEnd(xml: string, from: number): number {
  let quote = '';
  for (let at = from; at < xml.length; at += 1) {
    const ch = xml[at];
    if (quote !== '') {
      if (ch === quote) quote = '';
      continue;
    }
    if (ch === '"' || ch === "'") quote = ch;
    else if (ch === '>') return at;
  }
  return -1;
}

function parseAttrs(body: string): Map<string, string> {
  const attrs = new Map<string, string>();
  let at = 0;
  while (at < body.length) {
    while (at < body.length && WHITESPACE.has(body[at]!)) at += 1;
    const nameStart = at;
    while (at < body.length && !WHITESPACE.has(body[at]!) && body[at] !== '=' && body[at] !== '/') {
      at += 1;
    }
    if (at === nameStart) {
      at += 1;
      continue;
    }
    const name = body.slice(nameStart, at);
    while (at < body.length && WHITESPACE.has(body[at]!)) at += 1;
    if (body[at] !== '=') {
      attrs.set(name, '');
      continue;
    }
    at += 1;
    while (at < body.length && WHITESPACE.has(body[at]!)) at += 1;
    const quote = body[at];
    if (quote !== '"' && quote !== "'") {
      const valueStart = at;
      while (at < body.length && !WHITESPACE.has(body[at]!)) at += 1;
      attrs.set(name, decodeXmlText(body.slice(valueStart, at)));
      continue;
    }
    at += 1;
    const valueStart = at;
    const close = body.indexOf(quote, at);
    const valueEnd = close === -1 ? body.length : close;
    attrs.set(name, decodeXmlText(body.slice(valueStart, valueEnd)));
    at = valueEnd + 1;
  }
  return attrs;
}

const EMPTY_ATTRS: XmlAttrs = new Map();

/**
 * Walks `xml` start to finish, calling the handlers as it goes. Element names
 * arrive without their namespace prefix. Throws `XmlProblem` for a document
 * type or entity declaration.
 */
export function scanXml(xml: string, handlers: XmlHandlers): void {
  const length = xml.length;
  let at = 0;
  while (at < length) {
    const lt = xml.indexOf('<', at);
    if (lt === -1) {
      if (handlers.onText && lt !== at) handlers.onText(decodeXmlText(xml.slice(at)));
      return;
    }
    if (lt > at && handlers.onText) {
      handlers.onText(decodeXmlText(xml.slice(at, lt)));
    }
    if (xml.startsWith('<!--', lt)) {
      const end = xml.indexOf('-->', lt + 4);
      at = end === -1 ? length : end + 3;
      continue;
    }
    if (xml.startsWith('<![CDATA[', lt)) {
      const end = xml.indexOf(']]>', lt + 9);
      const stop = end === -1 ? length : end;
      handlers.onText?.(xml.slice(lt + 9, stop));
      at = end === -1 ? length : end + 3;
      continue;
    }
    if (xml.startsWith('<?', lt)) {
      const end = xml.indexOf('?>', lt + 2);
      at = end === -1 ? length : end + 2;
      continue;
    }
    if (xml.startsWith('<!', lt)) {
      const declaration = xml.slice(lt + 2, lt + 10).toUpperCase();
      if (declaration.startsWith('DOCTYPE') || declaration.startsWith('ENTITY')) {
        throw new XmlProblem(DOCTYPE_REFUSED);
      }
      const end = tagEnd(xml, lt + 2);
      at = end === -1 ? length : end + 1;
      continue;
    }
    if (xml.startsWith('</', lt)) {
      const end = xml.indexOf('>', lt + 2);
      const stop = end === -1 ? length : end;
      handlers.onClose?.(localName(xml.slice(lt + 2, stop).trim()));
      at = end === -1 ? length : end + 1;
      continue;
    }

    const end = tagEnd(xml, lt + 1);
    if (end === -1) return;
    let inner = xml.slice(lt + 1, end);
    const selfClosing = inner.endsWith('/');
    if (selfClosing) inner = inner.slice(0, -1);
    let nameEnd = 0;
    while (nameEnd < inner.length && !WHITESPACE.has(inner[nameEnd]!)) nameEnd += 1;
    const name = localName(inner.slice(0, nameEnd));
    if (name !== '') {
      const body = inner.slice(nameEnd);
      handlers.onOpen?.(name, body.trim() === '' ? EMPTY_ATTRS : parseAttrs(body), selfClosing);
      if (selfClosing) handlers.onClose?.(name);
    }
    at = end + 1;
  }
}
