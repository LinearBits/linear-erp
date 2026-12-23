import { forwardRef, Fragment, type CSSProperties, type ReactNode } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import { deliveryPaperLines, deliverySize, type DeliveryPart } from '../lib/deliveries';
import { text } from '../lib/documents';
import { mediumDay } from '../lib/format';
import { CompanyBlock, Meta, MUTED, PAPER, RULE, type PaperCompany } from './DocumentPaper';

export type DeliveryPaperKind = 'pick-list' | 'delivery-note';

export const DELIVERY_PAPER_TITLE: Readonly<Record<DeliveryPaperKind, string>> = {
  'pick-list': 'Pick list',
  'delivery-note': 'Delivery note',
};

const BOX: CSSProperties = {
  display: 'inline-block',
  width: 12,
  height: 12,
  border: '1px solid #1a1a1a',
  borderRadius: 2,
};

function SignLine({ label }: { readonly label: string }) {
  return (
    <div style={{ flex: 1 }}>
      <div style={{ borderBottom: `1px solid ${MUTED}`, height: 34 }} />
      <p style={{ ...PAPER.label, marginTop: 4 }}>{label}</p>
    </div>
  );
}

function Text({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <div style={{ minWidth: 0 }}>
      <p style={PAPER.label}>{label}</p>
      <p style={{ margin: 0, whiteSpace: 'pre-line' }}>{children}</p>
    </div>
  );
}

/**
 * A delivery on paper: the pick list the warehouse ticks off, or the note that
 * goes with the goods for the customer to sign. Neither shows a price. A
 * bundle is picked by its parts, which the pick list names under it.
 */
export const DeliveryPaper = forwardRef<
  HTMLDivElement,
  {
    readonly kind: DeliveryPaperKind;
    readonly delivery: ErpRecord;
    readonly company: PaperCompany;
    readonly warehouse: string;
    readonly parts?: readonly DeliveryPart[] | undefined;
  }
>(function DeliveryPaper({ kind, delivery, company, warehouse, parts = [] }, ref) {
  const picking = kind === 'pick-list';
  const status = String(delivery['status'] ?? '').toLowerCase();
  const stamp =
    status === 'cancelled' ? 'Cancelled' : status === 'draft' && !picking ? 'Draft' : '';
  const lines = deliveryPaperLines(delivery);
  const notes = text(delivery['notes']);
  const carrier = text(delivery['carrier']);
  const tracking = text(delivery['tracking_number']);
  const receivedBy = text(delivery['received_by']);
  return (
    <div ref={ref} data-paper="" style={PAPER.paper}>
      {stamp && (
        <div aria-hidden="true" style={PAPER.stamp}>
          {stamp}
        </div>
      )}
      <div style={PAPER.row}>
        <CompanyBlock company={company} />
        <div style={{ display: 'flex', flexDirection: 'column', gap: 6, alignItems: 'flex-end' }}>
          <p style={PAPER.docTitle}>{DELIVERY_PAPER_TITLE[kind]}</p>
          <Meta label="Number">{text(delivery['delivery_number'])}</Meta>
          <Meta label="Order">{text(delivery['order_number'])}</Meta>
          <Meta label="Date">
            {mediumDay((picking ? null : delivery['dispatched_at']) ?? delivery['created_at'])}
          </Meta>
        </div>
      </div>

      <div style={{ ...PAPER.row, marginTop: 26 }}>
        <Text label="Deliver to">
          <span style={{ fontWeight: 600, fontSize: 13 }}>
            {text(delivery['customer_name']) || 'Customer'}
          </span>
          {text(delivery['ship_to']) && `\n${text(delivery['ship_to'])}`}
        </Text>
        <div style={{ display: 'flex', gap: 24, textAlign: 'end' }}>
          {warehouse && <Text label={picking ? 'Pick from' : 'Sent from'}>{warehouse}</Text>}
          {carrier && <Text label="Carrier">{carrier}</Text>}
          {tracking && <Text label="Tracking number">{tracking}</Text>}
        </div>
      </div>

      <table style={PAPER.table}>
        <thead>
          <tr>
            {picking && <th style={{ ...PAPER.th, width: 28 }} aria-label="Picked" />}
            <th style={PAPER.th}>Item</th>
            <th style={{ ...PAPER.th, width: '34%' }}>Serial numbers and batches</th>
            <th style={{ ...PAPER.th, ...PAPER.num }}>Qty</th>
          </tr>
        </thead>
        <tbody>
          {lines.map((line) => {
            const picked = picking ? parts.filter((part) => part.line === line.index) : [];
            const cell = picked.length > 0 ? { ...PAPER.td, borderBottom: 0 } : PAPER.td;
            return (
              <Fragment key={line.key}>
                <tr>
                  {picking && <td style={cell}>{picked.length === 0 && <span style={BOX} />}</td>}
                  <td style={cell}>
                    <span style={{ fontWeight: 600 }}>{line.name}</span>
                    {line.detail && (
                      <span style={{ display: 'block', color: MUTED, fontSize: 11 }}>
                        {line.detail}
                      </span>
                    )}
                  </td>
                  <td style={{ ...cell, overflowWrap: 'anywhere' }}>{line.units}</td>
                  <td style={{ ...cell, ...PAPER.num }}>
                    {formatQuantity(line.quantity)}
                    {line.unit ? ` ${line.unit}` : ''}
                  </td>
                </tr>
                {picked.map((part, index) => {
                  const last = index === picked.length - 1;
                  const partCell = {
                    ...PAPER.td,
                    ...(last ? {} : { borderBottom: 0 }),
                    paddingTop: 0,
                  };
                  return (
                    <tr key={`${part.product_id}:${part.product_variant_id}`}>
                      <td style={partCell}>
                        <span style={BOX} />
                      </td>
                      <td style={{ ...partCell, paddingInlineStart: 14 }} colSpan={2}>
                        {part.name}
                        {part.sku && (
                          <span style={{ color: MUTED, fontSize: 11 }}>{` · ${part.sku}`}</span>
                        )}
                      </td>
                      <td style={{ ...partCell, ...PAPER.num }}>{formatQuantity(part.quantity)}</td>
                    </tr>
                  );
                })}
              </Fragment>
            );
          })}
        </tbody>
      </table>
      <p style={{ ...PAPER.small, marginTop: 10, textAlign: 'end' }}>{deliverySize(delivery)}</p>

      {notes && (
        <div style={{ marginTop: 24, borderTop: `1px solid ${RULE}`, paddingTop: 10 }}>
          <Text label="Notes">{notes}</Text>
        </div>
      )}
      <div style={{ display: 'flex', gap: 24, marginTop: 44, breakInside: 'avoid' }}>
        {picking ? (
          <>
            <SignLine label="Picked by" />
            <SignLine label="Checked by" />
          </>
        ) : receivedBy ? (
          <Text label="Received by">
            {[receivedBy, mediumDay(delivery['delivered_at'])].filter(Boolean).join(', ')}
          </Text>
        ) : (
          <>
            <SignLine label="Received by" />
            <SignLine label="Signature" />
            <SignLine label="Date" />
          </>
        )}
      </div>
    </div>
  );
});
