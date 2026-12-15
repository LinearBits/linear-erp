import { useMediaQuery } from '@/lib/utils/useMediaQuery';

/** The `lg` breakpoint, where the kit's split view puts its inspector beside the main area. */
const WIDE_QUERY = '(min-width: 1024px)';

/** Whether the viewport is wide enough for an inspector beside a list (false where unknown). */
export function useWideScreen(): boolean {
  return useMediaQuery(WIDE_QUERY);
}
