import { Skeleton } from '@linearbits/sdk/ui';

/** The placeholder a profile tab shows while its records load. */
export function SectionLoading() {
  return <Skeleton className="h-40 w-full" />;
}
