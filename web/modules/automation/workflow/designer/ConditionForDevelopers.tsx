import { chromeText, cn } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';

/** A condition on what a step answered, for whoever writes the condition of a branch by hand. */
export function ConditionForDevelopers({ condition }: { readonly condition: string }) {
  return (
    <details className={cn(chromeText.xs, 'text-ink3')}>
      <summary className="cursor-pointer">For developers</summary>
      <div className="mt-1 flex flex-wrap items-center gap-1.5">
        <code className="wrap-anywhere">{condition}</code>
        <CopyButton value={condition} label="Copy the condition" />
      </div>
    </details>
  );
}
