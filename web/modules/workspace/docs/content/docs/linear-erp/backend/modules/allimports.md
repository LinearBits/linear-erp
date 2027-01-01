---
sidebar_position: 1
---

# All Imports Module

`allimports` is a generated Go file, not a business module. It imports every backend module so that each one registers itself when the server starts.

After adding or removing a module folder, regenerate it from `backend/`:

```bash
go run ./tools/gen-allimports
```
