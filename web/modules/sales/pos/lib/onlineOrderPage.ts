import { hoursProblem, type OpeningHours } from './openingHours';

/** The company's online ordering page (`getOnlineOrderPage`, `saveOnlineOrderPage`). */
export interface OnlineOrderPageSettings {
  readonly link: string;
  readonly open: boolean;
  readonly takeaway: boolean;
  readonly delivery: boolean;
  readonly hours: readonly OpeningHours[];
  readonly prep_minutes: number;
  readonly min_order: number;
  readonly message: string;
  readonly category_ids: readonly string[];
  readonly product_ids: readonly string[];
  /** Products on the menu that cannot be ordered today. */
  readonly sold_out_ids: readonly string[];
  /** The product a delivery is charged with; empty for none. */
  readonly delivery_product_id: string;
  /** The branch whose tills get the orders; empty for every till. */
  readonly warehouse_id: string;
  /** The tills serve tables, without which the page stays closed. */
  readonly table_service: boolean;
}

export type OnlineOrderPageDraft = Omit<OnlineOrderPageSettings, 'link' | 'table_service'>;

export function draftOf(page: OnlineOrderPageSettings): OnlineOrderPageDraft {
  const { link: _link, table_service: _service, ...draft } = page;
  return draft;
}

export function orderingLink(link: string, origin: string): string {
  return link ? `${origin}/erp/order/${link}` : '';
}

/** What stands in the way of saving, "" when nothing does. */
export function draftProblem(draft: OnlineOrderPageDraft, tableService: boolean): string {
  const hours = hoursProblem(draft.hours);
  if (hours) return hours;
  if (!(draft.prep_minutes >= 0 && draft.prep_minutes <= 600))
    return 'An order takes 0 to 600 minutes to prepare.';
  if (!(draft.min_order >= 0)) return 'The smallest order must be zero or more.';
  if (!draft.open) return '';
  if (!tableService)
    return 'Turn on “Hospitality & KDS mode” in the point of sale settings before you open the page.';
  if (!draft.takeaway && !draft.delivery) return 'Offer collection, delivery or both.';
  if (draft.category_ids.length === 0 && draft.product_ids.length === 0)
    return 'Choose what is on the menu to open the page.';
  if (draft.hours.length === 0) return 'Give your opening hours to open the page.';
  return '';
}
