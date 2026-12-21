---
sidebar_position: 2
---

# Frontend Architecture

The Linear ERP frontend is built with React and TypeScript, and runs inside the LinearBits web app.

## Technology Stack

- **Framework**: React
- **Language**: TypeScript
- **Build tool**: Vite, run by the LinearBits web app
- **Styling**: Tailwind CSS, with design tokens shared across LinearBits
- **Server data**: a shared read cache that combines duplicate requests

## Project Structure

The frontend lives in the `web` folder of the `linear-erp` repository:

- `web/apps/erp`: the shell, with navigation, sessions and permissions.
- `web/modules`: one folder per business module, grouped by area.
- `web/erpPlatform`: the console for platform operators.
- `packages/erp-shared`: permission and route tables shared with the backend.

## Key Design Patterns

- **Module manifests**: each module has a `module.ts` file that declares its records, fields, pages and permissions. The shell builds navigation and standard screens from it.
- **Isolated modules**: modules never import one another. An automated check enforces this.
- **Permission checks**: the interface hides what a person cannot use, and the server checks every request again.
