---
sidebar_position: 1
---

# All Imports Module

`allimports` (`backend/internal/modules/allimports/allimports.go`) is a generated Go registration package rather than a business module. It blank-imports all **56 backend plugin modules** so every module's `init()` hook runs and registers its manifest with `pluginkit.RegisterModule` when the ERP boots.

## Why it exists

The composition root (`internal/platform/app`) iterates over `pluginkit` registrations without hardcoding module names at compile time. Package tests that cannot import `internal/platform/app` (to avoid import cycles with `adapters/http`) blank-import `allimports` directly to populate the full plugin registry.

## Regenerating

After adding or removing a directory under `backend/internal/modules/`, regenerate `allimports.go` from `backend/`:

```bash
GOWORK=off go -C backend run ./tools/gen-allimports
```

Never edit `allimports.go` by hand; `TestAllImportsRegistersPlugins` verifies every module is registered.
