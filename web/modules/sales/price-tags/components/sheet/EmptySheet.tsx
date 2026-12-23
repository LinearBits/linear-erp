import { LayoutGridIcon } from 'lucide-react';
import { appLink } from '../../dashboard/navLink';

export function EmptySheet() {
  return (
    <div className="sheet-preview__empty">
      <span className="sheet-preview__empty-icon" aria-hidden="true">
        <LayoutGridIcon size={22} />
      </span>
      <h3>Nothing to print yet</h3>
      <p>
        Choose a template or a blank label size. Add products to print a separate tag for each item.
      </p>
      <nav aria-label="Start a print job" className="sheet-preview__starts">
        <a {...appLink('templates')} className="button button--primary">
          Browse templates
        </a>
        <a {...appLink('labels')} className="button">
          Browse label sizes
        </a>
        <a {...appLink('products')} className="button">
          Manage products
        </a>
      </nav>
    </div>
  );
}
