/** Permission action aliases, maintained by hand to match backend/internal/platform/authcore/rbac_catalog.generated.go. */

export const GENERATED_ACTION_ALIASES: Record<string, string> = {
  "read": "view",
  "list": "view",
  "show": "view",
  "update": "edit",
  "write": "edit",
  "modify": "edit",
  "remove": "delete",
  "destroy": "delete",
  "post": "create",
  "submit": "create"
};

export const GENERATED_CANONICAL_ACTIONS = [
  "view",
  "create",
  "edit",
  "delete",
  "export",
  "import",
  "archive",
  "restore",
  "void",
  "approve",
  "configure",
  "manage",
  "assign",
  "access",
  "publish",
  "receive",
  "platform",
  "admin"
] as const;

/** Map legacy/admin action names to canonical actions (read→view, update→edit). */
export function normalizeGeneratedAction(action: string): string {
  if (!action) return action;
  const key = action.toLowerCase().trim();
  return GENERATED_ACTION_ALIASES[key] ?? key;
}
