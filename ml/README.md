# ERP ML workspace

Keep `linear-erp-oss` and `linear-bits-oss` as sibling checkouts. This workspace owns the
ERP service; the shared `linearml-core` source comes from
`../../linear-bits-oss/ml/packages/core`. Python 3.12.16 is selected by `.python-version`.

Run these commands from `linear-erp/ml`:

```sh
uv sync --package linearml-erp --extra all --extra tf
uv run --package linearml-erp linear-ml-erp list
make check-locks
make images
```

The image targets pass the shared package as a Docker BuildKit named context.
For a nonstandard checkout location, set `CORE_CONTEXT=/absolute/path/to/packages/core`.
The direct equivalent for the ERP image, from the same directory, is:

```sh
docker build --build-context linearml-core=../../linear-bits-oss/ml/packages/core \
  -f services/erp/Dockerfile -t linearml-erp:local .
```

`make labeling-image` builds the separate Label Studio runtime. Its NumPy 2.2
dependencies are isolated from the production ERP runtime's NumPy 1.26 lock.
Use its CLI from this directory with
`uv run --project tooling/labeling linear-ml-erp label init` or `label sync`.
The runtime protocol, authentication and host settings are documented in
[`tooling/labeling/README.md`](tooling/labeling/README.md).

Keep `uv.lock` and `tooling/labeling/uv.lock` committed with their respective
manifests. `--frozen` image installs consume those exact locks. Run these extracted-service commands from this workspace. The integrated
platform keeps its independent service workspace in `linear-bits-oss/ml`.
