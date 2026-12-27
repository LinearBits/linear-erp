import { BILLING_REPLIES } from './replyBilling';
import { FIX_REPLIES } from './replyFixes';
import { GENERAL_REPLIES } from './replyGeneral';
import { INTERNAL_NOTES } from './replyNotes';
import { ORDER_REPLIES } from './replyOrders';
import type { ReplyTemplate } from './replyParts';

/** Loaded with the ticket page only: a `module.ts` or surface file never imports it. */
export const REPLY_TEMPLATES: readonly ReplyTemplate[] = [
  ...GENERAL_REPLIES,
  ...ORDER_REPLIES,
  ...BILLING_REPLIES,
  ...FIX_REPLIES,
  ...INTERNAL_NOTES,
];
