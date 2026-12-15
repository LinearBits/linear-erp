import { hueForName } from '@linearbits/sdk';
import { cn } from '@linearbits/sdk/ui';
import { monogram } from '@erp/kit/supplyStock';

/**
 * A product's picture filling its frame, or a monogram on the name's hue when
 * it has none. The caller sizes and clips the frame.
 */
export function ProductThumb({
  name,
  image,
  monogramClassName,
  zoomOnHover = false,
}: {
  readonly name: string;
  readonly image: string;
  readonly monogramClassName?: string | undefined;
  /** Grows the picture slightly while a `group` ancestor is hovered. */
  readonly zoomOnHover?: boolean | undefined;
}) {
  if (image) {
    return (
      <img
        src={image}
        alt=""
        loading="lazy"
        className={cn(
          'size-full object-cover',
          zoomOnHover &&
            'transition-transform duration-300 group-hover:scale-[1.03] motion-reduce:transition-none',
        )}
      />
    );
  }
  return (
    <span
      aria-hidden="true"
      data-erp-hue={hueForName(name)}
      className={cn(
        'grid size-full place-items-center bg-[radial-gradient(120%_120%_at_0%_0%,var(--eh-soft-2),var(--eh-soft)_60%)] font-bold tracking-tight text-[var(--eh-ink)]',
        monogramClassName,
      )}
    >
      {monogram(name)}
    </span>
  );
}
