# Label Studio runtime

[Label Studio](https://labelstud.io/) is a web tool for labeling text and images. This environment creates its projects, copies finished labels back for training, and runs a backend that suggests labels from the ERP's models.

Run these commands from the ML workspace root, `linear-erp/ml`:

```sh
uv sync --project tooling/labeling --frozen
uv run --project tooling/labeling linear-ml-erp label init
uv run --project tooling/labeling linear-ml-erp label sync
uv run --project tooling/labeling python -m linearml_erp.labeling.wsgi
```

| Command | What it does |
| --- | --- |
| `label init` | Creates the labeling projects in Label Studio |
| `label sync` | Copies labels from Label Studio for training |
| `python -m linearml_erp.labeling.wsgi` | Runs the backend that suggests labels, on port 9090. Set `LABEL_STUDIO_ML_PORT` to change it. |

The runtime has its own environment and lock file because the Label Studio SDK needs NumPy 2.2, while the ERP service uses a later version. The ERP service's `--extra all` does not install any labeling dependency.

`LINEAR_ML_LABELING__URL` and `LINEAR_ML_LABELING__API_KEY` configure the Label Studio client used by `label init` and `label sync`. `BASIC_AUTH_USER` and `BASIC_AUTH_PASS` protect the ML backend's `/health`, `/setup`, and `/predict` endpoints when both are set. The ERP API key is a separate credential; it does not replace these Label Studio credentials. `LINEAR_ML_LS_TASK` chooses the task whose model suggests labels; the default is `nlp.sentiment`. The other `LINEAR_ML_*` [settings](../../services/erp/README.md#configuration) apply here too.

To run Label Studio itself, use the `labeling` profile of the host's Compose file, `linear-bits/ml/docker-compose.yml`. It serves Label Studio on `http://localhost:8085` and does not start this backend. Build the backend's image with `make labeling-image`, and pass both `BASIC_AUTH_USER` and `BASIC_AUTH_PASS` to its container to protect it.

Requests with an untrusted Host or browser Origin are rejected before the upstream adapter reads their bodies. The default `LABEL_STUDIO_ML_ALLOWED_HOSTS` is `localhost,127.0.0.1,label-studio-ml`; configure explicit proxy hostnames when using a reverse proxy.

Text classifiers preserve supplied domain IDs and other task data. For a single identity column that is not a model feature, a missing ID uses the Label Studio task ID, or a deterministic request-local row ID for an unsaved task. Composite identities, null IDs, and identities used as model features require explicit task data and produce a clear error when absent.

The built-in sentiment model declares class 0 as negative and class 1 as positive. Existing project choices with those names are matched case-insensitively and returned in their exact configured spelling, independent of display order. Entirely renamed custom choices retain ordinal mapping and must be arranged in model class order; no synonym mapping is inferred. Mixed canonical/custom names are rejected when their meaning is ambiguous.

The backend source is the official HumanSignal commit `0dfa4923c2a05d4ce00b2e8c18b37e935b35bb73`, pinned with an archive SHA-256. That release pins `semver` to 3.0.x. `pyproject.toml` overrides it with a patched 3.x parser, and the lock file selects 3.2.1.

Run the integration contracts with:

```sh
uv run --project tooling/labeling --group test pytest tooling/labeling/tests
```

The tests exercise the actual HTTP adapter, Basic authentication, schema setup, pre-label result mapping, project separation, and Label Studio client authentication/project creation/export over a mocked HTTP transport. They do not certify a production Label Studio instance or the numerical compatibility of every persisted model artifact with the isolated environment.
