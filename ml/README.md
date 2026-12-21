# ERP machine learning workspace

The Python workspace for Linear ERP's predictions. It holds a service that trains and serves models, and a separate runtime for labeling training data. The ERP itself runs without either one.

## Layout

| Path | Contents |
| --- | --- |
| [`services/erp/`](services/erp/README.md) | `linear-ml-erp`: 34 prediction tasks with a command line tool, an API and a web console |
| [`services/erp/conf/`](services/erp/conf/README.md) | Training settings, one file per task |
| [`tooling/labeling/`](tooling/labeling/README.md) | The Label Studio runtime, with its own environment and lock file |
| `docker/labeling.Dockerfile` | The image for the labeling runtime |
| `Makefile` | The [commands](#commands) below |

The shared package `linearml-core` is not here. It comes from the host, in `../../linear-bits/ml/packages/core`, so keep `linear-erp` and `linear-bits` side by side.

## Set up

You need [uv](https://docs.astral.sh/uv/). It reads Python 3.12.16 from `.python-version`.

Run these from `linear-erp/ml`:

```bash
uv sync --package linearml-erp --extra all --extra tf
uv run --package linearml-erp linear-ml-erp list
```

The second command prints the 34 tasks by domain. No database is needed for it. The [service guide](services/erp/README.md) covers smaller installs, training and serving.

## Commands

| Command | What it does |
| --- | --- |
| `make sync` | Installs the service with every extra and TensorFlow |
| `make check-locks` | Confirms both lock files match their manifests |
| `make image` | Builds the service image, `linearml-erp:local` |
| `make labeling-image` | Builds the labeling image, `linearml-labeling:local` |
| `make images` | Builds both |

## Tests

```bash
uv run ruff check .
uv run pytest services/erp
```

The architecture check runs with the standard library alone, from the repository root:

```bash
make ml-arch
```

## Images

The image targets pass the shared package to Docker as a named build context. If your host checkout is somewhere else, set `CORE_CONTEXT`:

```bash
make image CORE_CONTEXT=/absolute/path/to/packages/core
```

To build the ERP image without Make, run from this directory:

```bash
docker build --build-context linearml-core=../../linear-bits/ml/packages/core \
  -f services/erp/Dockerfile -t linearml-erp:local .
```

The service image starts the API on port 8093. The labeling image listens on port 9090.

## Lock files

`uv.lock` and `tooling/labeling/uv.lock` are committed with their manifests, and images install exactly what they pin. The two are separate because the labeling SDK needs NumPy 2.2 while the service uses a later version.

After you change a dependency, run `uv lock`, or `uv lock --project tooling/labeling`, then `make check-locks`.

The host has its own ML workspace in `linear-bits/ml`. The two do not share an environment.
