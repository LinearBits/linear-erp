import type { DocumentKind } from '../catalog';

export const STARTER_STYLES = [
  { id: 'simple', label: 'Simple' },
  { id: 'bold', label: 'Bold' },
  { id: 'formal', label: 'Formal' },
  { id: 'compact', label: 'Compact' },
  { id: 'services', label: 'Services' },
  { id: 'bilingual', label: 'Arabic and English' },
] as const;

export type StarterStyle = (typeof STARTER_STYLES)[number]['id'];

/**
 * A ready-made print layout in the server's Handlebars, not in the language
 * of the message templates. `content` must stay one plain literal: the Go test
 * `starter_documents_test.go` reads it from these files and renders it.
 */
export interface StarterDocumentTemplate {
  readonly id: string;
  readonly name: string;
  readonly category: DocumentKind;
  readonly style: StarterStyle;
  /** When to pick this one. */
  readonly when: string;
  readonly description: string;
  readonly defaultForKind?: boolean | undefined;
  readonly content: string;
}
