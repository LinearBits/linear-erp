"""Canonical structured JSON logging via linearml_core.logging."""

from __future__ import annotations

import logging
import sys
from typing import Any

from linearml_core.auth import is_production
from linearml_core.logging import configure_json_logging, redact_value

from linearml_erp.core.config import get_settings

_CONFIGURED = False


class _StructuredLogger:
    """Thin keyword-friendly adapter over stdlib logging + linearml_core JsonFormatter."""

    def __init__(self, logger: logging.Logger) -> None:
        self._logger = logger

    def _emit(
        self, level: int, event: str, *args: Any, exc_info: Any = None, **fields: Any
    ) -> None:
        if not self._logger.isEnabledFor(level):
            return
        extra = redact_value(fields) if fields else {}
        if not isinstance(extra, dict):
            extra = {}
        self._logger.log(level, event, *args, exc_info=exc_info, extra=extra)

    def debug(self, event: str, *args: Any, **fields: Any) -> None:
        self._emit(logging.DEBUG, event, *args, **fields)

    def info(self, event: str, *args: Any, **fields: Any) -> None:
        self._emit(logging.INFO, event, *args, **fields)

    def warning(self, event: str, *args: Any, **fields: Any) -> None:
        self._emit(logging.WARNING, event, *args, **fields)

    warn = warning

    def error(self, event: str, *args: Any, exc_info: Any = None, **fields: Any) -> None:
        self._emit(logging.ERROR, event, *args, exc_info=exc_info, **fields)

    def exception(self, event: str, *args: Any, **fields: Any) -> None:
        self._emit(logging.ERROR, event, *args, exc_info=True, **fields)


def configure_logging() -> None:
    global _CONFIGURED
    if _CONFIGURED:
        return
    settings = get_settings()
    if is_production(settings.environment):
        configure_json_logging(
            level=settings.log_level,
            service="linearml-erp",
            env=settings.environment,
            stream=sys.stdout,
        )
    else:
        level = getattr(logging, settings.log_level.upper(), logging.INFO)
        logging.basicConfig(format="%(levelname)s %(name)s %(message)s", level=level)
    _CONFIGURED = True


def get_logger(name: str | None = None) -> _StructuredLogger:
    configure_logging()
    return _StructuredLogger(logging.getLogger(name or "linearml_erp"))
