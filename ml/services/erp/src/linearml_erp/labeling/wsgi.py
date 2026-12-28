"""WSGI entrypoint for the Label Studio ML backend.

Exposes :class:`~linearml_erp.labeling.ml_backend.LinearMLBackend` over HTTP so a
Label Studio project can request model-assisted pre-labels
(``/predict``, ``/setup``, ``/health``). This is what the ``label-studio-ml``
compose service runs::

    python -m linearml_erp.labeling.wsgi        # honours LABEL_STUDIO_ML_PORT (9090)

``label_studio_ml`` is an optional dependency in ``tooling/labeling``; the
module imports cleanly without it so the rest of the package is unaffected — the
server just refuses to start with a clear message.
"""

from __future__ import annotations

import os
from typing import Any
from urllib.parse import urlsplit

from linearml_erp.core.logging import get_logger
from linearml_erp.labeling.ml_backend import LinearMLBackend

log = get_logger(__name__)


def create_wsgi_app() -> Any:
    """Build the Label Studio ML Flask app in the isolated labeling runtime."""
    from label_studio_ml.api import init_app  # optional dep

    application = init_app(model_class=LinearMLBackend)
    _configure_browser_boundary(application)
    return application


def _configure_browser_boundary(application: Any) -> None:
    from werkzeug.exceptions import SecurityError
    from werkzeug.sansio.utils import host_is_trusted
    from werkzeug.wrappers import Response
    from werkzeug.wsgi import get_host

    hosts = [
        host.strip()
        for host in os.getenv(
            "LABEL_STUDIO_ML_ALLOWED_HOSTS", "localhost,127.0.0.1,label-studio-ml"
        ).split(",")
        if host.strip()
    ]
    if not hosts or "*" in hosts:
        raise ValueError("LABEL_STUDIO_ML_ALLOWED_HOSTS must contain explicit trusted hosts")
    application.config["TRUSTED_HOSTS"] = hosts
    if application.extensions.get("linearml_browser_boundary"):
        return
    previous = application.wsgi_app

    def guarded(environ: Any, start_response: Any) -> Any:
        trusted = application.config["TRUSTED_HOSTS"]
        try:
            get_host(environ, trusted_hosts=trusted)
        except SecurityError:
            return Response("Host not allowed", status=400)(environ, start_response)
        if origin := environ.get("HTTP_ORIGIN"):
            try:
                parsed = urlsplit(origin)
                valid = (
                    parsed.scheme in {"http", "https"}
                    and not (
                        parsed.username
                        or parsed.password
                        or parsed.path
                        or parsed.query
                        or parsed.fragment
                    )
                    and (parsed.port is None or 0 < parsed.port <= 65535)
                    and host_is_trusted(parsed.netloc, trusted)
                )
            except ValueError:
                valid = False
            if not valid:
                return Response("Origin not allowed", status=403)(environ, start_response)
        return previous(environ, start_response)

    application.wsgi_app = guarded
    application.extensions["linearml_browser_boundary"] = True


# Importable WSGI callable for gunicorn/uwsgi: ``linearml_erp.labeling.wsgi:app``.
# ``None`` when label-studio-ml isn't installed or its API drifted.
try:
    app: Any = create_wsgi_app()
except Exception as exc:  # pragma: no cover - optional dep / API drift
    log.warning("ls_wsgi.init_failed", error=str(exc))
    app = None


def main() -> None:
    if app is None:
        raise SystemExit(
            "Run from the ML workspace root: "
            "uv run --project tooling/labeling python -m linearml_erp.labeling.wsgi"
        )
    raw_port = os.getenv("LABEL_STUDIO_ML_PORT") or os.getenv("PORT") or "9090"
    try:
        port = int(raw_port)
    except ValueError as exc:
        raise SystemExit(f"Invalid port value {raw_port!r}: expected 1..65535") from exc
    if not 1 <= port <= 65535:
        raise SystemExit(f"Invalid port value {port}: expected 1..65535")
    log.info("ls_wsgi.start", port=port, task=os.getenv("LINEAR_ML_LS_TASK", "nlp.sentiment"))
    app.run(host="0.0.0.0", port=port)  # bound to all interfaces: container service


if __name__ == "__main__":
    main()
