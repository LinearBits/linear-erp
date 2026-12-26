import { memo, useMemo } from 'react';
import type { Product, ProjectSettings } from '../../lib/types';
import { useFontsVersion } from '../../hooks/useFontsVersion';
import { resolveLabel } from '../../lib/labelRender';
import { MM_TO_PX } from '../../lib/units';
import { getLabelSize, makeLabelSize } from '../../catalog/sizes';
import { addDays, isoDay } from '../../lib/dates';
import { LabelCanvas } from './LabelCanvas';
import type { LabelTemplate, TemplateTheme } from '@linearbits/label-templates';
import { instantiateTemplate } from '../../templates/instantiate';

/**
 * A week-long sample offer that starts today, so previews never read as
 * expired. It stops at the end of the year so the dates print without one.
 */
export function sampleOfferDays(today: Date): {
  validFrom: string;
  validUntil: string;
} {
  const validFrom = isoDay(today);
  const yearEnd = `${today.getFullYear()}-12-31`;
  const weekOut = addDays(validFrom, 6) ?? validFrom;
  return { validFrom, validUntil: weekOut < yearEnd ? weekOut : yearEnd };
}

export const TEMPLATE_SAMPLE_PRODUCT: Product = {
  id: 'sample',
  name: 'Roasted Coffee 250g',
  nameAr: 'قهوة محمصة ٢٥٠ جم',
  price: 18500,
  oldPrice: 21000,
  packQty: 250,
  unit: 'g',
  sku: 'SKU-1042',
  barcode: '6221031492105',
  category: 'Beverages',
  sizes: ['S', 'M', 'L', 'XL'],
  brand: 'Sunrise',
  origin: 'Egypt',
  ...sampleOfferDays(new Date()),
};

const CLOTHING_SAMPLE: Product = {
  ...TEMPLATE_SAMPLE_PRODUCT,
  name: 'Classic Cotton T-Shirt',
  nameAr: 'تي شيرت قطن كلاسيك',
  price: 34900,
  oldPrice: 49900,
  packQty: undefined,
  unit: undefined,
  sku: 'TS-1042',
  barcode: '2000000010427',
  brand: 'Linea',
};

interface TemplatePreviewProps {
  template: LabelTemplate;
  theme?: TemplateTheme | undefined;
  settings: ProjectSettings;
  /** Box the preview scales itself into. */
  maxWidthPx?: number | undefined;
  maxHeightPx?: number | undefined;
  product?: Product | null | undefined;
  /** Renders at this size instead of the template's default catalog size. */
  size?: { widthMm: number; heightMm: number; sizeId: string | null } | undefined;
  /** Accessible name; without one the preview is decorative. */
  label?: string | undefined;
}

export function templatePreviewContext(
  template: LabelTemplate,
  settings: ProjectSettings,
  product?: Product | null,
): { product: Product; settings: ProjectSettings } {
  const fallback =
    template.category === 'clothing' ||
    template.tags.includes('fashion') ||
    template.tags.includes('clothing')
      ? CLOTHING_SAMPLE
      : TEMPLATE_SAMPLE_PRODUCT;
  const defaultProduct = template.defaults
    ? {
        id: `template-preview:${template.id}`,
        ...template.defaults.product,
      }
    : fallback;
  const previewSettings = template.defaults
    ? {
        ...settings,
        locale: template.defaults.locale,
        currency: template.defaults.currency,
      }
    : settings;
  return { product: product ?? defaultProduct, settings: previewSettings };
}

export const TemplatePreview = memo(function TemplatePreview({
  template,
  theme,
  settings,
  maxWidthPx = 240,
  maxHeightPx = 170,
  product,
  size,
  label,
}: TemplatePreviewProps) {
  const widthMm = size?.widthMm;
  const heightMm = size?.heightMm;
  const sizeId = size?.sizeId;
  const fontsVersion = useFontsVersion();
  const resolved = useMemo(() => {
    void fontsVersion;
    const labelSize =
      widthMm !== undefined && heightMm !== undefined
        ? makeLabelSize(sizeId ?? null, widthMm, heightMm)
        : (() => {
            const sizeDef = getLabelSize(template.defaultSizeId);
            return makeLabelSize(template.defaultSizeId, sizeDef?.widthMm, sizeDef?.heightMm);
          })();
    const data = instantiateTemplate({
      template,
      themeId: theme?.id,
      size: labelSize,
    });
    const preview = templatePreviewContext(template, settings, product);
    return resolveLabel(data, preview.product, {
      settings: preview.settings,
      preview: true,
    });
  }, [template, theme, settings, product, widthMm, heightMm, sizeId, fontsVersion]);

  const naturalWidth = resolved.widthMm * MM_TO_PX;
  const naturalHeight = resolved.heightMm * MM_TO_PX;
  const scale = Math.min(maxWidthPx / naturalWidth, maxHeightPx / naturalHeight, 1.4);

  return (
    <div
      className={scale < 0.5 ? 'template-preview template-preview--thumb' : 'template-preview'}
      style={{ width: naturalWidth * scale, height: naturalHeight * scale }}
      dir={template.rtl ? 'rtl' : undefined}
      lang={template.rtl ? 'ar' : undefined}
      role={label ? 'img' : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
    >
      <LabelCanvas
        key={theme?.id ?? 'default'}
        resolved={resolved}
        scale={scale}
        className="template-preview__canvas"
      />
    </div>
  );
});
