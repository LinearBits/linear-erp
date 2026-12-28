"""Structured logging via structlog."""

from __future__ import annotations

import json
import logging
import sys

import structlog
from linearml_core.auth import is_production
from linearml_core.logging import JsonFormatter, RequestIdFilter

from linearml_erp.core.config import get_settings

_CONFIGURED = False


class _PassthroughJsonFormatter(JsonFormatter):
    """Wrap stdlib/uvicorn records in JSON without double-encoding structlog JSON."""

    def format(self, record: logging.LogRecord) -> str:
        msg = record.getMessage()
        if not record.exc_info and msg.startswith("{") and msg.endswith("}"):
            try:
                if isinstance(json.loads(msg), dict):
                    return msg
            except ValueError:
                pass
        return super().format(record)


def configure_logging() -> None:
    global _CONFIGURED
    if _CONFIGURED:
        return
    settings = get_settings()
    level = getattr(logging, settings.log_level.upper(), logging.INFO)
    # Match pad/core: JSON in production/staging, human console in development.
    use_json = is_production(settings.environment)
    if use_json:
        root = logging.getLogger()
        root.setLevel(level)
        for handler in list(root.handlers):
            if isinstance(handler, logging.StreamHandler) and not isinstance(
                handler.formatter, _PassthroughJsonFormatter
            ):
                root.removeHandler(handler)
        if not any(
            isinstance(h.formatter, _PassthroughJsonFormatter) for h in root.handlers if h.formatter
        ):
            handler = logging.StreamHandler(sys.stderr)
            handler.setFormatter(_PassthroughJsonFormatter())
            handler.addFilter(RequestIdFilter())
            root.addHandler(handler)
    else:
        logging.basicConfig(format="%(message)s", level=level)
    renderer = structlog.processors.JSONRenderer() if use_json else structlog.dev.ConsoleRenderer()
    structlog.configure(
        processors=[
            structlog.contextvars.merge_contextvars,
            structlog.processors.add_log_level,
            structlog.processors.TimeStamper(fmt="iso"),
            structlog.processors.StackInfoRenderer(),
            renderer,
        ],
        wrapper_class=structlog.make_filtering_bound_logger(level),
        cache_logger_on_first_use=True,
    )
    _CONFIGURED = True


def get_logger(name: str | None = None) -> structlog.stdlib.BoundLogger:
    configure_logging()
    return structlog.get_logger(name)
