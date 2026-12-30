import type { ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { mailBlocks, type MailSpan } from '../lib/mailMarks';

function Words({
  spans,
  name,
}: {
  readonly spans: readonly MailSpan[];
  readonly name: string;
}): ReactNode {
  return spans.map((span, index) => {
    const words = span.text.replaceAll('{name}', () => name);
    if (span.bold) return <strong key={index}>{words}</strong>;
    if (span.italic) return <em key={index}>{words}</em>;
    // Not a link here: a click must not leave a draft that is not saved.
    if (span.href) {
      return (
        <span key={index} title={span.href} className="text-[var(--eh-ink)] underline">
          {words}
        </span>
      );
    }
    return <span key={index}>{words}</span>;
  });
}

/** A draft as it will read, before the server writes the real email. */
export function CampaignDraftPreview({
  company,
  subject,
  message,
  buttonLabel,
  sampleName,
}: {
  readonly company: string;
  readonly subject: string;
  readonly message: string;
  readonly buttonLabel: string;
  readonly sampleName: string;
}) {
  const blocks = mailBlocks(message);
  return (
    <div
      className={cn(
        chromeText.sm,
        'flex flex-col gap-2.5 rounded-[var(--radius)] border border-edge bg-panel2 p-4 text-ink wrap-anywhere',
      )}
    >
      {company && <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{company}</p>}
      <p className={cn(chromeText.title, 'm-0')}>
        {subject ? (
          <Words name={sampleName} spans={[{ text: subject }]} />
        ) : (
          'Your subject shows here'
        )}
      </p>
      {blocks.length === 0 && (
        <p className="m-0 text-ink3">Your message shows here as you write it.</p>
      )}
      {blocks.map((block, index) => {
        if ('items' in block) {
          const List = block.kind === 'bullets' ? 'ul' : 'ol';
          return (
            <List
              key={index}
              className={cn(
                'm-0 flex flex-col gap-1 ps-5',
                block.kind === 'bullets' ? 'list-disc' : 'list-decimal',
              )}
            >
              {block.items.map((spans, at) => (
                <li key={at}>
                  <Words name={sampleName} spans={spans} />
                </li>
              ))}
            </List>
          );
        }
        return (
          <p
            key={index}
            className={cn(
              'm-0 whitespace-pre-line',
              block.kind !== 'paragraph' && 'font-semibold',
              block.kind === 'heading' && chromeText.base,
            )}
          >
            {block.lines.map((spans, at) => (
              <span key={at}>
                {at > 0 && '\n'}
                <Words name={sampleName} spans={spans} />
              </span>
            ))}
          </p>
        );
      })}
      {buttonLabel.trim() && (
        <span className="self-start rounded-[var(--radius)] bg-[var(--eh-ink)] px-3 py-1.5 font-medium text-panel">
          {buttonLabel}
        </span>
      )}
      <p className={cn(chromeText.xs, 'm-0 border-t border-edge pt-2 text-ink3')}>
        Your address and the link to stop these emails are added for you.
      </p>
    </div>
  );
}
