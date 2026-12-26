import type { JSX, ReactNode } from 'react';
import {
  AlignCenterIcon,
  AlignCenterHorizontalIcon,
  AlignLeftIcon,
  AlignRightIcon,
  ArrowDownToLineIcon,
  ArrowUpToLineIcon,
  BoldIcon,
  CaseLowerIcon,
  CaseUpperIcon,
  ItalicIcon,
  StrikethroughIcon,
  TypeIcon,
  UnderlineIcon,
} from 'lucide-react';
import type { FontToken, TextStyle } from '../../lib/types';
import { FONTS, FONT_OPTIONS } from '../../lib/fonts';
import {
  ColorField,
  IconButton,
  InspectorSection,
  NumberField,
  Segmented,
  ToggleRow,
} from './controls';
import { drawsShadow, drawsStroke, formatFieldValue, type TextBox } from './inspectorMath';
import {
  BoxFields,
  OutlineFields,
  ShadowFields,
  effectsSummary,
  type EffectChange,
  type StyleControlsProps,
} from './ElementInspectorShared';

interface TypographySectionProps extends StyleControlsProps {
  /**
   * Set for a multi-selection: the keys whose values differ. The section then
   * offers only the controls every text and price element shares.
   */
  mixed?: ReadonlySet<keyof TextStyle> | undefined;
  note?: ReactNode | undefined;
}

export function TypographySection({
  style,
  rtlHint,
  onPatch,
  mixed,
  note,
}: TypographySectionProps): JSX.Element {
  const multi = mixed !== undefined;
  const isMixed = (key: keyof TextStyle) => mixed?.has(key) ?? false;
  const fontSummary = isMixed('fontToken') ? 'Mixed fonts' : FONTS[style.fontToken].name;
  const sizeSummary = isMixed('sizePt')
    ? 'mixed sizes'
    : `${formatFieldValue(style.sizePt, 1, 'pt')} pt`;

  return (
    <InspectorSection
      id="typography"
      title="Typography"
      summary={`${fontSummary} · ${sizeSummary}`}
    >
      {note ? <p className="inspector__note">{note}</p> : null}
      <div className="inspector-grid inspector-grid--font">
        <label className="field">
          <span>Font</span>
          <select
            value={isMixed('fontToken') ? '' : style.fontToken}
            onChange={(event) => onPatch({ fontToken: event.target.value as FontToken }, 'font')}
          >
            {isMixed('fontToken') ? (
              <option value="" disabled>
                Mixed
              </option>
            ) : null}
            {FONT_OPTIONS.map((token) => (
              <option key={token} value={token}>
                {FONTS[token].name}
              </option>
            ))}
          </select>
        </label>
        <NumberField
          label="Size"
          unit="pt"
          value={style.sizePt}
          mixed={isMixed('sizePt')}
          step={1}
          min={4}
          max={200}
          onCommit={(sizePt) => onPatch({ sizePt })}
        />
      </div>
      <div className="inspector-toolbar">
        <div className="icon-group" role="group" aria-label="Text style">
          <IconButton
            title="Bold"
            active={!isMixed('weight') && style.weight === 700}
            mixed={isMixed('weight')}
            onClick={() => {
              const bold = isMixed('weight') || style.weight !== 700;
              onPatch({ weight: bold ? 700 : 400 }, 'bold', bold);
            }}
          >
            <BoldIcon size={14} />
          </IconButton>
          <IconButton
            title="Italic"
            active={!isMixed('italic') && (style.italic ?? false)}
            mixed={isMixed('italic')}
            onClick={() => {
              const italic = isMixed('italic') || !style.italic;
              onPatch({ italic }, 'italic', italic);
            }}
          >
            <ItalicIcon size={14} />
          </IconButton>
          {multi ? null : (
            <>
              <IconButton
                title="Underline"
                active={style.underline ?? false}
                onClick={() =>
                  onPatch({ underline: !style.underline }, 'underline', !style.underline)
                }
              >
                <UnderlineIcon size={14} />
              </IconButton>
              <IconButton
                title="Strikethrough"
                active={style.strikethrough ?? false}
                onClick={() =>
                  onPatch(
                    { strikethrough: !style.strikethrough },
                    'strikethrough',
                    !style.strikethrough,
                  )
                }
              >
                <StrikethroughIcon size={14} />
              </IconButton>
            </>
          )}
        </div>
        <div className="icon-group" role="group" aria-label="Case">
          <IconButton
            title="Uppercase"
            active={
              !isMixed('textCase') &&
              !isMixed('uppercase') &&
              (style.textCase === 'uppercase' || (style.uppercase && !style.textCase))
            }
            mixed={isMixed('textCase') || isMixed('uppercase')}
            onClick={() => {
              const active =
                isMixed('textCase') ||
                isMixed('uppercase') ||
                (style.textCase !== 'uppercase' && !(style.uppercase && !style.textCase));
              onPatch({ textCase: active ? 'uppercase' : 'none' }, 'textCase', active);
            }}
          >
            <CaseUpperIcon size={15} />
          </IconButton>
          <IconButton
            title="Lowercase"
            active={!isMixed('textCase') && style.textCase === 'lowercase'}
            mixed={isMixed('textCase')}
            onClick={() => {
              const active = isMixed('textCase') || style.textCase !== 'lowercase';
              onPatch({ textCase: active ? 'lowercase' : 'none' }, 'textCase', active);
            }}
          >
            <CaseLowerIcon size={15} />
          </IconButton>
          <IconButton
            title="Title Case"
            active={!isMixed('textCase') && style.textCase === 'titlecase'}
            mixed={isMixed('textCase')}
            onClick={() => {
              const active = isMixed('textCase') || style.textCase !== 'titlecase';
              onPatch({ textCase: active ? 'titlecase' : 'none' }, 'textCase', active);
            }}
          >
            <TypeIcon size={15} />
          </IconButton>
        </div>
      </div>
      <div className="inspector-grid">
        <div className="field">
          <span>Align</span>
          <Segmented
            ariaLabel="Horizontal alignment"
            value={isMixed('align') ? null : style.align}
            onChange={(align) => onPatch({ align }, 'align')}
            options={[
              { value: 'left', title: 'Left', icon: <AlignLeftIcon size={14} /> },
              {
                value: 'center',
                title: 'Centre',
                icon: <AlignCenterIcon size={14} />,
              },
              {
                value: 'right',
                title: 'Right',
                icon: <AlignRightIcon size={14} />,
              },
            ]}
          />
        </div>
        <div className="field">
          <span>Vertical</span>
          <Segmented
            ariaLabel="Vertical alignment"
            value={isMixed('valign') ? null : style.valign}
            onChange={(valign) => onPatch({ valign }, 'valign')}
            options={[
              { value: 'top', title: 'Top', icon: <ArrowUpToLineIcon size={14} /> },
              {
                value: 'middle',
                title: 'Middle',
                icon: <AlignCenterHorizontalIcon size={14} />,
              },
              {
                value: 'bottom',
                title: 'Bottom',
                icon: <ArrowDownToLineIcon size={14} />,
              },
            ]}
          />
        </div>
        <NumberField
          label="Line height (×)"
          value={style.lineHeight}
          mixed={isMixed('lineHeight')}
          step={0.05}
          min={0.6}
          max={3}
          onCommit={(lineHeight) => onPatch({ lineHeight })}
        />
        <NumberField
          label="Tracking"
          ariaLabel="Tracking (thousandths of an em)"
          value={style.letterSpacing ?? 0}
          mixed={isMixed('letterSpacing')}
          step={5}
          min={-100}
          max={500}
          onCommit={(letterSpacing) => onPatch({ letterSpacing })}
        />
      </div>
      <ColorField
        label="Colour"
        value={style.color}
        mixed={isMixed('color')}
        onChange={(color) => onPatch({ color })}
      />
      {multi ? null : (
        <>
          <ToggleRow
            label="Right to left"
            checked={style.rtl ?? rtlHint ?? false}
            onChange={(rtl) => onPatch({ rtl }, 'rtl', rtl)}
          />
          <ToggleRow
            label="Auto-fit text"
            hint="Shrinks the type until it fits the frame"
            checked={style.autoFit ?? false}
            onChange={(autoFit) => onPatch({ autoFit }, 'autofit', autoFit)}
          />
        </>
      )}
    </InspectorSection>
  );
}

export function TextEffectsSection({
  style,
  onPatch,
  box,
  onBox,
}: Omit<StyleControlsProps, 'rtlHint'> & {
  /** The filled box behind a text or price element. */
  box: TextBox | undefined;
  onBox: EffectChange<TextBox>;
}): JSX.Element {
  return (
    <InspectorSection
      id="effects"
      title="Effects"
      defaultOpen={false}
      summary={effectsSummary([
        ['Outline', drawsStroke(style.stroke)],
        ['Shadow', drawsShadow(style.shadow)],
        ['Box', Boolean(box)],
      ])}
    >
      <OutlineFields
        stroke={style.stroke}
        onChange={(stroke, toggled) =>
          onPatch({ stroke }, toggled ? 'outline' : undefined, Boolean(stroke))
        }
      />
      <ShadowFields
        shadow={style.shadow}
        onChange={(shadow, toggled) =>
          onPatch({ shadow }, toggled ? 'shadow' : undefined, Boolean(shadow))
        }
      />
      <BoxFields box={box} textColor={style.color} onChange={onBox} />
    </InspectorSection>
  );
}
