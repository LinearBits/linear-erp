import {
  type CSSProperties,
  type KeyboardEvent as ReactKeyboardEvent,
  useId,
  useMemo,
  useRef,
} from 'react';
import { CheckIcon, PaletteIcon, RulerIcon } from 'lucide-react';
import type { LabelTemplate, TemplateTheme } from '@linearbits/label-templates';
import { CUSTOM_SIZE_LIMITS, getLabelSize, groupSizes } from '../catalog/sizes';
import { tooltipProps } from '../components/app/useTooltip';
import { classNames } from './GalleryCards';
import {
  CUSTOM_SIZE_ID,
  type SizeChoice,
  customSizeHint,
  templateSizeOptions,
} from './galleryState';

export function SizeChooser({
  template,
  choice,
  onChange,
}: {
  template: LabelTemplate;
  choice: SizeChoice;
  onChange(choice: SizeChoice): void;
}) {
  const selectId = useId();
  const hintId = useId();
  const groups = useMemo(() => {
    return groupSizes(templateSizeOptions(template));
  }, [template]);

  const custom = choice.sizeId === CUSTOM_SIZE_ID;
  const { minMm, maxMm } = CUSTOM_SIZE_LIMITS;
  const customHint = custom ? customSizeHint(choice, template.minSizeMm) : null;
  const invalid = customHint?.warning ?? false;
  const hint = customHint ? customHint.text : getLabelSize(choice.sizeId)?.description;

  const customValue = (value: number) => (Number.isFinite(value) ? value : '');

  return (
    <div className="template-detail__section">
      <label className="template-detail__label" htmlFor={selectId}>
        <RulerIcon size={14} aria-hidden="true" /> Size
      </label>
      <select
        id={selectId}
        className="template-detail__select"
        value={choice.sizeId}
        aria-describedby={hint ? hintId : undefined}
        onChange={(event) => onChange({ ...choice, sizeId: event.target.value })}
      >
        {groups.map((group) => (
          <optgroup key={group.id} label={group.name}>
            {group.sizes.map((size) => (
              <option key={size.id} value={size.id}>
                {size.name}
              </option>
            ))}
          </optgroup>
        ))}
        <option value={CUSTOM_SIZE_ID}>Custom size…</option>
      </select>
      {custom ? (
        <div className="template-detail__custom">
          <input
            type="number"
            inputMode="decimal"
            min={minMm}
            max={maxMm}
            value={customValue(choice.customWidthMm)}
            aria-invalid={invalid || undefined}
            aria-describedby={hintId}
            onChange={(event) =>
              onChange({
                ...choice,
                customWidthMm: event.target.valueAsNumber,
              })
            }
            aria-label="Width in millimetres"
          />
          <span aria-hidden="true">×</span>
          <input
            type="number"
            inputMode="decimal"
            min={minMm}
            max={maxMm}
            value={customValue(choice.customHeightMm)}
            aria-invalid={invalid || undefined}
            aria-describedby={hintId}
            onChange={(event) =>
              onChange({
                ...choice,
                customHeightMm: event.target.valueAsNumber,
              })
            }
            aria-label="Height in millimetres"
          />
          <span className="template-detail__unit">mm</span>
        </div>
      ) : null}
      {hint ? (
        <p id={hintId} className={classNames('template-detail__hint', invalid && 'is-warning')}>
          {hint}
        </p>
      ) : null}
    </div>
  );
}

export function ThemeSwatches({
  template,
  activeTheme,
  onSelect,
}: {
  template: LabelTemplate;
  activeTheme: TemplateTheme;
  onSelect(themeId: string): void;
}) {
  const labelId = useId();
  const refs = useRef<Array<HTMLButtonElement | null>>([]);
  const count = template.themes.length;

  const handleKeyDown = (event: ReactKeyboardEvent<HTMLButtonElement>, index: number) => {
    const rtl = getComputedStyle(event.currentTarget).direction === 'rtl';
    const forward = rtl ? 'ArrowLeft' : 'ArrowRight';
    const backward = rtl ? 'ArrowRight' : 'ArrowLeft';
    let next = -1;
    if (event.key === forward || event.key === 'ArrowDown') {
      next = (index + 1) % count;
    } else if (event.key === backward || event.key === 'ArrowUp') {
      next = (index - 1 + count) % count;
    } else if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = count - 1;
    if (next < 0) return;
    event.preventDefault();
    onSelect(template.themes[next]!.id);
    refs.current[next]?.focus();
  };

  return (
    <div className="template-detail__section">
      <div className="template-detail__label" id={labelId}>
        <PaletteIcon size={14} aria-hidden="true" /> Colourway
        <span className="template-detail__label-value">{activeTheme.name}</span>
      </div>
      <div className="template-detail__swatches" role="radiogroup" aria-labelledby={labelId}>
        {template.themes.map((theme, index) => {
          const checked = theme.id === activeTheme.id;
          return (
            <button
              key={theme.id}
              ref={(element) => {
                refs.current[index] = element;
              }}
              type="button"
              role="radio"
              aria-checked={checked}
              aria-label={theme.name}
              {...tooltipProps(theme.name)}
              tabIndex={checked ? 0 : -1}
              className={classNames('template-swatch', checked && 'is-active')}
              style={
                {
                  '--pt-swatch-accent': theme.accent,
                  '--pt-swatch-paper': theme.paper,
                  '--pt-swatch-ink': theme.accentInk,
                } as CSSProperties
              }
              onClick={() => onSelect(theme.id)}
              onKeyDown={(event) => handleKeyDown(event, index)}
            >
              {checked ? <CheckIcon size={13} strokeWidth={3} /> : null}
            </button>
          );
        })}
      </div>
    </div>
  );
}
