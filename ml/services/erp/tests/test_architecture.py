"""Architecture invariants for the linearml-erp ML package.

Enforces layer isolation, zero cross-domain task coupling, zero circular
imports, and a shrink-only 600 LOC ceiling across production source files.
Executable both under pytest and directly with stdlib Python (`python3 ...`).
"""

from __future__ import annotations

import ast
from collections import defaultdict
from pathlib import Path

SRC_ROOT = Path(__file__).resolve().parents[1] / "src" / "linearml_erp"
MAX_NEW_FILE_LINES = 600
LEGACY_FILE_LINE_CEILINGS: dict[str, int] = {}


def _collect_prod_modules() -> tuple[dict[str, set[str]], dict[str, int]]:
    edges: dict[str, set[str]] = defaultdict(set)
    line_counts: dict[str, int] = {}

    for py_file in sorted(SRC_ROOT.rglob("*.py")):
        rel = py_file.relative_to(SRC_ROOT).as_posix()
        text = py_file.read_text(encoding="utf-8")
        lines = 0 if not text else len(text.splitlines())
        line_counts[rel] = lines

        parts = list(py_file.relative_to(SRC_ROOT).with_suffix("").parts)
        if parts and parts[-1] == "__init__":
            parts.pop()
        mod_name = "linearml_erp" + ("." + ".".join(parts) if parts else "")

        tree = ast.parse(text, filename=rel)
        deps = edges[mod_name]
        for node in ast.walk(tree):
            if isinstance(node, ast.Import):
                for alias in node.names:
                    if alias.name.startswith("linearml_erp.") and alias.name != mod_name:
                        deps.add(alias.name)
            elif (
                isinstance(node, ast.ImportFrom)
                and node.module
                and node.module.startswith("linearml_erp")
                and node.module != mod_name
            ):
                deps.add(node.module)
    return edges, line_counts


def test_core_layer_isolation() -> None:
    edges, _ = _collect_prod_modules()
    violations: list[str] = []
    for src, deps in sorted(edges.items()):
        if not src.startswith("linearml_erp.core"):
            continue
        for dst in sorted(deps):
            if dst == "linearml_erp" or dst.startswith("linearml_erp.core"):
                continue
            # registry_tasks dynamically discovers @register decorators in linearml_erp.tasks.
            if src == "linearml_erp.core.registry_tasks" and dst == "linearml_erp.tasks":
                continue
            violations.append(f"{src} -> {dst}")
    assert not violations, f"ML core layer violations: {violations}"


def test_zero_cross_task_or_upper_imports() -> None:
    edges, _ = _collect_prod_modules()
    violations: list[str] = []
    for src, deps in sorted(edges.items()):
        if not src.startswith("linearml_erp.tasks."):
            continue
        src_parts = src.split(".")
        if len(src_parts) < 3:
            continue
        src_family = ".".join(src_parts[:3])
        for dst in sorted(deps):
            if (
                dst.startswith("linearml_erp.tasks.")
                and not dst.startswith(src_family + ".")
                and dst != src_family
            ):
                violations.append(f"{src} -> {dst} (cross-family task import)")
            elif dst.startswith(
                ("linearml_erp.api", "linearml_erp.ui", "linearml_erp.cli", "linearml_erp.labeling")
            ):
                violations.append(f"{src} -> {dst} (task importing upper layer)")
    assert not violations, f"ML task boundary violations: {violations}"


def test_zero_circular_imports() -> None:
    edges, _ = _collect_prod_modules()
    index = 0
    indices: dict[str, int] = {}
    low: dict[str, int] = {}
    on_stack: set[str] = set()
    stack: list[str] = []
    cycles: list[list[str]] = []

    def strong_connect(v: str) -> None:
        nonlocal index
        indices[v] = low[v] = index
        index += 1
        stack.append(v)
        on_stack.add(v)
        for w in sorted(edges.get(v, set())):
            if w not in indices:
                strong_connect(w)
                low[v] = min(low[v], low[w])
            elif w in on_stack:
                low[v] = min(low[v], indices[w])
        if low[v] == indices[v]:
            scc: list[str] = []
            while True:
                w = stack.pop()
                on_stack.remove(w)
                scc.append(w)
                if w == v:
                    break
            if len(scc) > 1:
                cycles.append(sorted(scc))

    for node in sorted(edges):
        if node not in indices:
            strong_connect(node)
    assert not cycles, f"ML circular imports detected: {cycles}"


def test_file_size_ratchet() -> None:
    _, line_counts = _collect_prod_modules()
    violations: list[str] = []
    for rel, lines in sorted(line_counts.items()):
        ceiling = LEGACY_FILE_LINE_CEILINGS.get(rel)
        if ceiling is not None:
            if lines > ceiling:
                violations.append(f"{rel}: {lines} > legacy ceiling {ceiling}")
        elif lines > MAX_NEW_FILE_LINES:
            violations.append(f"{rel}: {lines} > {MAX_NEW_FILE_LINES} LOC cap")
    for rel, ceiling in LEGACY_FILE_LINE_CEILINGS.items():
        if rel not in line_counts:
            violations.append(f"{rel}: stale ceiling entry (file missing; ceiling {ceiling})")
    assert not violations, f"ML file size violations: {violations}"


if __name__ == "__main__":
    test_core_layer_isolation()
    test_zero_cross_task_or_upper_imports()
    test_zero_circular_imports()
    test_file_size_ratchet()
    print(
        "linearml_erp architecture check passed "
        f"(0 violations, 0 cycles, {len(LEGACY_FILE_LINE_CEILINGS)} legacy >600 LOC ratchets)."
    )
