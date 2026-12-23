import { useState } from 'react';
import { CheckIcon, CopyIcon } from 'lucide-react';
import { announce, Btn, cn, INPUT_CLS } from '@linearbits/sdk/ui';

/**
 * A read-only value with a Copy button: a one-time API key, an invite link.
 * `describedBy` names the element that explains the value.
 */
export function CopyValue({
  label,
  value,
  describedBy,
}: {
  readonly label: string;
  readonly value: string;
  readonly describedBy?: string | undefined;
}) {
  const [copied, setCopied] = useState<'yes' | 'failed' | null>(null);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied('yes');
      announce(`${label} copied`);
    } catch {
      setCopied('failed');
    }
  };
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-center gap-2">
        <input
          readOnly
          aria-label={label}
          aria-describedby={describedBy}
          value={value}
          onFocus={(e) => e.currentTarget.select()}
          className={cn(INPUT_CLS, 'min-w-0 flex-1 font-mono')}
        />
        <Btn
          variant="primary"
          icon={
            copied === 'yes' ? (
              <CheckIcon className="size-3.5" />
            ) : (
              <CopyIcon className="size-3.5" />
            )
          }
          onClick={() => void copy()}
        >
          {copied === 'yes' ? 'Copied' : 'Copy'}
        </Btn>
      </div>
      {copied === 'failed' && (
        <p role="alert" className="text-bad">
          Could not copy. Select the text and copy it by hand.
        </p>
      )}
    </div>
  );
}
