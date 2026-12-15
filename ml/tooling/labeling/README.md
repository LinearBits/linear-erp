# Label Studio runtime

Run these commands from the ML workspace root:

```sh
uv sync --project tooling/labeling --frozen
uv run --project tooling/labeling linear-ml-erp label init
uv run --project tooling/labeling linear-ml-erp label sync
uv run --project tooling/labeling python -m linearml_erp.labeling.wsgi
```

This replaces the former shared ERP `--extra labeling` installation. The runtime has its own environment and lock because the maintained Label Studio SDK requires NumPy 2.2, while the shared ML workspace retains its existing numerical stack. ERP `--extra all` no longer installs the legacy Flask/Jinja/Werkzeug dependencies from the obsolete PyPI backend release.

`LINEAR_ML_LABELING__URL` and `LINEAR_ML_LABELING__API_KEY` configure the Label Studio client used by `label init` and `label sync`. `BASIC_AUTH_USER` and `BASIC_AUTH_PASS` protect the ML backend's `/health`, `/setup`, and `/predict` endpoints when both are set. The ERP API key is a separate credential; it does not replace these Label Studio credentials. `LINEAR_ML_LS_TASK`, `LABEL_STUDIO_ML_PORT`, and the existing ERP model configuration retain their meanings.

The Compose `labeling` profile uses `docker/labeling.Dockerfile` for the ML backend and preserves its existing localhost port and ERP configuration. Set both `BASIC_AUTH_USER` and `BASIC_AUTH_PASS` in the ML workspace `.env` to protect that backend; Compose forwards them into the container.

Requests with an untrusted Host or browser Origin are rejected before the upstream adapter reads their bodies. The default `LABEL_STUDIO_ML_ALLOWED_HOSTS` is `localhost,127.0.0.1,label-studio-ml`; configure explicit proxy hostnames when using a reverse proxy. The service retains its IPv4 listener and localhost Compose publication.

Text classifiers preserve supplied domain IDs and other task data. For a single identity column that is not a model feature, a missing ID uses the Label Studio task ID, or a deterministic request-local row ID for an unsaved task. Composite identities, null IDs, and identities used as model features require explicit task data and produce a clear error when absent.

The built-in sentiment model declares class 0 as negative and class 1 as positive. Existing project choices with those names are matched case-insensitively and returned in their exact configured spelling, independent of display order. Entirely renamed custom choices retain ordinal mapping and must be arranged in model class order; no synonym mapping is inferred. Mixed canonical/custom names are rejected when their meaning is ambiguous.

The backend source is the official HumanSignal commit `0dfa4923c2a05d4ce00b2e8c18b37e935b35bb73`, pinned with an archive SHA-256. Its current semver constraint selects 3.0.4, which has advisory GHSA-3qgw-g8j9-rcg4 in `bump_build`/prerelease handling; this backend only parses versions and bumps the minor component. This conditional dependency advisory remains documented; the isolated environment is not represented as having a zero-advisory scan.

Run the integration contracts with:

```sh
uv run --project tooling/labeling --group test pytest tooling/labeling/tests
```

The tests exercise the actual HTTP adapter, Basic authentication, schema setup, pre-label result mapping, project separation, and Label Studio client authentication/project creation/export over a mocked HTTP transport. They do not certify a production Label Studio instance or the numerical compatibility of every persisted model artifact with the isolated environment.
