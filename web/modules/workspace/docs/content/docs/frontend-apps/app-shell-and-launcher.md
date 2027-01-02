---
sidebar_position: 1
---

# Workspace Shell, Launcher & Navigation

The ERP shell (`web/apps/erp/shell/`) integrates seamlessly into the LinearBits workspace rail, header, and global search while preserving strict chunk isolation.

## Shell Components

- **Workspace Gate & Onboarding (`WorkspaceGate.tsx`)**: Resolves the active `{ tenantId, companyId }`. Users without a company workspace see pending workspace invitations, workspace creation onboarding (`CreateWorkspaceSheet`), and standalone tools (`/erp/docs`, `/erp/dev-tools`).
- **9-Dots App Launcher & `/erp/apps` (`AppLauncher.tsx`, `AppLauncherMenu.tsx`)**: Displays every accessible ERP module tile built from generated menu metadata (`shell/menu/*.generated.ts`). Supports pinning (`P` shortcut), recent apps, accent-insensitive search, and admin tiles.
- **Unified Sidebar (`ErpSidebarContent`)**: Groups modules by domain, keeps pinned screens at the top, supports instant screen filtering with keyboard arrow navigation, and remembers collapsed groups per user (`useErpPrefs`).
- **Header Utilities (`ErpHeaderContext`)**: Hosts workspace/company switchers, recent screens, a Quick Calculator (supporting discounts before tax and 2-decimal rounding), record creation shortcuts, and pending approvals.
