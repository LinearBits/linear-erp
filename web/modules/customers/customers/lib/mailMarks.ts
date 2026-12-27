/**
 * The marks a campaign's message may hold, read the way the server reads them
 * (`mailmarkup`): enough to show a draft before it is saved. The email itself
 * is always written by the server.
 */
export type MailSpan = {
  readonly text: string;
  readonly bold?: boolean;
  readonly italic?: boolean;
  readonly href?: string;
};

export type MailBlock =
  | { readonly kind: 'heading' | 'subheading' | 'paragraph'; readonly lines: readonly MailSpan[][] }
  | { readonly kind: 'bullets' | 'numbers'; readonly items: readonly MailSpan[][] };

const SPAN = /\*\*(.+?)\*\*|\*(.+?)\*|\[([^\]\n]+)\]\((https?:\/\/[^\s)]+)\)/g;

export function mailSpans(line: string): MailSpan[] {
  const spans: MailSpan[] = [];
  let at = 0;
  for (const match of line.matchAll(SPAN)) {
    if (match.index > at) spans.push({ text: line.slice(at, match.index) });
    if (match[1]) spans.push({ text: match[1], bold: true });
    else if (match[2]) spans.push({ text: match[2], italic: true });
    else spans.push({ text: match[3] ?? '', href: match[4] ?? '' });
    at = match.index + match[0].length;
  }
  if (at < line.length) spans.push({ text: line.slice(at) });
  return spans;
}

export function mailBlocks(message: string): MailBlock[] {
  const blocks: MailBlock[] = [];
  const add = (kind: 'bullets' | 'numbers', text: string) => {
    const last = blocks.at(-1);
    if (last?.kind === kind) (last.items as MailSpan[][]).push(mailSpans(text));
    else blocks.push({ kind, items: [mailSpans(text)] });
  };
  let open: MailSpan[][] | null = null;
  for (const raw of message.replace(/\r\n?/g, '\n').split('\n')) {
    const line = raw.trim();
    const heading = /^(#{1,2})\s+(.+)$/.exec(line);
    const bullet = /^-\s+(.+)$/.exec(line);
    const number = /^\d+\.\s+(.+)$/.exec(line);
    if (!line || heading || bullet || number) open = null;
    if (heading) {
      const kind = heading[1] === '#' ? 'heading' : 'subheading';
      blocks.push({ kind, lines: [mailSpans(heading[2] ?? '')] });
    } else if (bullet) add('bullets', bullet[1] ?? '');
    else if (number) add('numbers', number[1] ?? '');
    else if (line) {
      if (open) open.push(mailSpans(line));
      else {
        open = [mailSpans(line)];
        blocks.push({ kind: 'paragraph', lines: open });
      }
    }
  }
  return blocks;
}
