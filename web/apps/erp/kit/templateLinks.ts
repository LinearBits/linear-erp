/** Kept apart from `recordTemplates`: every page loads the palette that reads these. */
import type { ErpEntitySurface } from './entity';

/** Where one surface's own templates are kept. */
export function recordTemplateSurface(surface: Pick<ErpEntitySurface, 'entity'>): string {
  return `entity:${surface.entity}`;
}

export const TEMPLATE_PARAM = 'template';

/** A create form's address with one of its templates already chosen. */
export function withTemplate(createHref: string, templateId: string): string {
  const [path = '', query] = createHref.split('?', 2);
  const params = new URLSearchParams(query);
  params.set(TEMPLATE_PARAM, templateId);
  return `${path}?${params}`;
}
