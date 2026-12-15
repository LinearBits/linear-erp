/** What a receipt template prints, in the fields of the ERP's receipt templates. */
export interface ReceiptTemplateSpec {
  /** Paper width: 58 or 80 mm till rolls, or A4. */
  paperSize: '58' | '80' | 'A4';
  fontSize: 'small' | 'medium' | 'large';
  headerText: string | null;
  footerText: string | null;
  promotionalMessage: string | null;
  showCompanyLogo: boolean;
  showBarcode: boolean;
  showCustomerInfo: boolean;
  showCashierName: boolean;
}

interface BundleBase {
  /** Stable bundle identifier, shared by every pack that includes it. */
  id: string;
  name: string;
  description: string;
}

/** A receipt template the till prints with. */
export interface ReceiptTemplateBundle extends BundleBase {
  kind: 'receipt_template';
  receipt: ReceiptTemplateSpec;
}

/** One of the ERP's built-in workflow templates, installed as a disabled workflow. */
export interface WorkflowBundle extends BundleBase {
  kind: 'workflow';
  /** The ERP's built-in workflow template id. */
  template: string;
}

/** One of the ERP's built-in business rule templates, installed as a draft rule. */
export interface LogicBundle extends BundleBase {
  kind: 'logic';
  /** The business rule the template is for. */
  logicKey: string;
  /** The ERP's built-in logic template id. */
  template: string;
}

export type Bundle = ReceiptTemplateBundle | WorkflowBundle | LogicBundle;

export type BundleKind = Bundle['kind'];

/** A starter pack for one kind of business. */
export interface Pack {
  id: string;
  name: string;
  description: string;
  /** The kinds of business the pack is for. */
  industries: string[];
  /** ERP apps (plugin ids) the pack turns on. */
  requiredModules: string[];
  /** The bundles the pack creates, in the order it creates them. */
  bundleIds: string[];
}

/** Every pack and the bundles they reference. */
export interface Catalog {
  version: string;
  packs: Pack[];
  bundles: Bundle[];
}
