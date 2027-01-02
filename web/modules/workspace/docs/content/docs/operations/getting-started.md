---
sidebar_position: 1
---

# Workspace Setup & Running Locally

Linear ERP runs embedded inside the LinearBits host (`../linear-bits`) alongside sibling repositories `../linear-job` and `../linear-memory-language`.

## Required Toolchain

- **Go** `1.26.11` (for backend checks and building the host binary with `-tags erp_embedded`)
- **Node.js** `24.19.0` (for Vite, Vitest, typecheck, and generator scripts)
- **Python** `3.11+` (plus Python `3.12.16` with `uv` for the optional ERP ML service)
- **PostgreSQL** `18` & **C compiler / make** (for linking the vendored Zen Rust native library)

## Side-by-Side Checkout Layout

```text
workspace/
├── linear-bits/              # Host platform, shared Go & UI packages, web bundler
├── linear-erp/               # ERP backend, web modules, add-ons, ML service
├── linear-job/               # Linear Jobs suite
└── linear-memory-language/   # Memory Language web suite
```

## Quickest Local Run (Community Stack)

```bash
make -C ../linear-bits install
make -C linear-erp backend-native
make -C ../linear-bits community-dev
```

When the sibling private ops bundle is present, `community-dev`, `start`, and `seed-owner-erp` automatically seed the default `LINEARBITS` owner workspace (`Noor Shop`, `Totsy Joy`, and `LinearBits Platform`) with products, stock, POS registers, HR, CRM, and finance books. Open `/erp` to explore those companies or create a fresh workspace at `/erp/workspaces`.
