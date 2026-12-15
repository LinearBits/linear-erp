export const MAX_PRODUCTION_FILE_LINES = 600;

/**
 * Grandfathered oversized production files under linear-erp/web.
 * Shrink-only ratchet: listed files may shrink toward <=600 LOC but never grow,
 * and net-new >600 LOC files fail scripts/check-arch.mjs.
 */
export const FILE_SIZE_RATCHET = {
  'apps/erp/shell/public/GuestFlowsPages.tsx': 844,
  'apps/erp/shell/public/PublicSitePages.tsx': 863,
  'apps/erp/shell/public/data/features.ts': 1414,
  'apps/erp/shell/public/data/modules.ts': 696,
  'erpPlatform/PlatformTenantsTab.tsx': 640,
  'erpPlatform/api/platformApi.ts': 826,
  'modules/automation/dev-tools/cron/cron.ts': 1236,
  'modules/sales/price-tags/components/canvas/CanvasWorkspace.tsx': 938,
  'modules/sales/price-tags/components/canvas/ElementLayer.tsx': 1081,
  'modules/sales/price-tags/components/design/DesignPanel.tsx': 1150,
  'modules/sales/price-tags/components/editor/StudioTools.tsx': 704,
  'modules/sales/price-tags/components/export/ExportDialogViews.tsx': 892,
  'modules/sales/price-tags/components/export/exportDialogModel.ts': 669,
  'modules/sales/price-tags/components/inspector/ElementInspector.tsx': 744,
  'modules/sales/price-tags/components/inspector/ElementInspectorMediaSections.tsx': 654,
  'modules/sales/price-tags/components/inspector/ElementInspectorTextSections.tsx': 720,
  'modules/sales/price-tags/components/inspector/controls.tsx': 1057,
  'modules/sales/price-tags/components/label/LabelCanvas.tsx': 655,
  'modules/sales/price-tags/components/products/ImportDialog.tsx': 1036,
  'modules/sales/price-tags/components/products/ProductEditDialog.tsx': 732,
  'modules/sales/price-tags/components/products/ProductsPanel.tsx': 817,
  'modules/sales/price-tags/components/sheet/SheetPreview.tsx': 1207,
  'modules/sales/price-tags/gallery/TemplateGalleryPage.tsx': 777,
  'modules/sales/price-tags/lib/adBlocks.ts': 1005,
  'modules/sales/price-tags/lib/badges.ts': 725,
  'modules/sales/price-tags/lib/barcode.ts': 603,
  'modules/sales/price-tags/lib/csvImport.ts': 791,
  'modules/sales/price-tags/lib/labelRender.ts': 1330,
  'modules/sales/price-tags/lib/pdfExport.ts': 1489,
  'modules/sales/price-tags/lib/preflight.ts': 896,
  'modules/sales/price-tags/lib/pricing.ts': 663,
  'modules/sales/price-tags/lib/svgExport.ts': 610,
  'modules/sales/price-tags/store/persistence.ts': 1144,
  'modules/sales/price-tags/store/projectStore.ts': 1247,
};
