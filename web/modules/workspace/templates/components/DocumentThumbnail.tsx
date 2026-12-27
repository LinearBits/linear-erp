import { useEffect, useRef, useState } from 'react';
import { FileTextIcon } from 'lucide-react';
import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { previewKey, renderPreview, type PreviewTarget } from '../lib/preview';

/** True once the element has come near the screen; a page of layouts is not rendered all at once. */
function useSeen() {
  const ref = useRef<HTMLDivElement>(null);
  const [seen, setSeen] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (seen || !el) return;
    if (typeof IntersectionObserver === 'undefined') {
      setSeen(true);
      return;
    }
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) setSeen(true);
      },
      { rootMargin: '200px' },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [seen]);
  return [ref, seen] as const;
}

/**
 * The top of the page a layout prints, drawn small by the same server preview
 * the sheet uses. A picture only: it takes no focus and no clicks.
 */
export function DocumentThumbnail({
  target,
  className,
}: {
  readonly target: PreviewTarget;
  readonly className?: string | undefined;
}) {
  const [ref, seen] = useSeen();
  const preview = useErpResource(seen ? previewKey(target) : null, (signal) =>
    renderPreview(target, signal),
  );
  return (
    <div
      ref={ref}
      aria-hidden="true"
      className={cn(
        'pointer-events-none relative flex h-44 justify-center overflow-hidden rounded-[var(--radius)] border border-edge bg-panel2',
        className,
      )}
    >
      {preview.data?.html ? (
        <iframe
          title={`${target.title}, small preview`}
          tabIndex={-1}
          sandbox=""
          srcDoc={preview.data.html}
          className="mt-2.5 h-[44rem] w-[50rem] shrink-0 origin-top scale-[0.31] border-0 bg-white shadow-md"
        />
      ) : preview.error || preview.data ? (
        <span
          className={cn(chromeText.xs, 'flex flex-col items-center gap-1.5 self-center text-ink3')}
        >
          <FileTextIcon className="size-6" />
          No preview right now
        </span>
      ) : (
        <Skeleton className="m-3 h-auto w-full" />
      )}
    </div>
  );
}
