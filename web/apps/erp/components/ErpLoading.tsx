import { Loader2Icon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';

/** A centred spinner with a sentence: the one loading state ERP screens share. */
export function ErpLoading({ label }: { readonly label: string }) {
  return (
    <div className="flex min-h-0 flex-1 items-center justify-center p-8" role="status">
      <p className={cn(chromeText.sm, 'flex items-center gap-2 text-ink3')}>
        <Loader2Icon
          aria-hidden="true"
          className="size-4 animate-spin motion-reduce:animate-none"
        />
        {label}
      </p>
    </div>
  );
}
