#!/usr/bin/env python3
"""Check that the Grafana dashboard is valid and only queries existing metrics.

- the dashboard file parses as JSON and has panels;
- its v2 structure (dashboard.grafana.app/v2) holds together: every panel
  placed in the layout exists, and every transformation has the
  {"kind": "Transformation", "group": "<id>"} shape (Grafana silently drops
  the ones that do not, e.g. the v2beta1 {"kind": "<id>", "spec": {"id": ...}});
- every tautulli_* metric named in a panel query is defined in
  internal/metrics/*.go (a Go string literal "tautulli_..."); histogram
  series (_bucket, _sum, _count) count as their base metric.

Usage: test/dashboard/check_dashboard.py [dashboard.json] [metrics-dir]
Exits 1 and lists the problems otherwise. Run by the "grafana-dashboard"
pre-commit hook, so the Pre-commit Checks workflow runs it on every PR.
"""

import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
METRIC = re.compile(r"\btautulli_[a-z0-9_]+\b")
GO_LITERAL = re.compile(r'"(tautulli_[a-z0-9_]+)"')
SERIES_SUFFIXES = ("_bucket", "_sum", "_count")


def defined_metrics(metrics_dir: Path) -> set[str]:
    names = set()
    for path in sorted(metrics_dir.glob("*.go")):
        if path.name.endswith("_test.go"):
            continue
        names.update(GO_LITERAL.findall(path.read_text(encoding="utf-8")))
    return names


def queries(node, where="$"):
    """Yields (location, PromQL expression) for every "expr" in the dashboard."""
    if isinstance(node, dict):
        for key, value in node.items():
            if key == "expr" and isinstance(value, str):
                yield where, value
            else:
                yield from queries(value, f"{where}.{key}")
    elif isinstance(node, list):
        for index, value in enumerate(node):
            yield from queries(value, f"{where}[{index}]")


def panel_titles(dashboard) -> dict[str, str]:
    """Maps an element key (v2 schema) to its panel title, for readable errors."""
    return {key: element.get("spec", {}).get("title", key) for key, element in dashboard.get("elements", {}).items()}


def layout_references(node):
    """Yields the element names the layout places (ElementReference)."""
    if isinstance(node, dict):
        if node.get("kind") == "ElementReference" and "name" in node:
            yield node["name"]
        for value in node.values():
            yield from layout_references(value)
    elif isinstance(node, list):
        for value in node:
            yield from layout_references(value)


def structure_problems(dashboard) -> list[str]:
    problems = []
    elements = dashboard.get("elements")
    if not isinstance(elements, dict) or not elements:
        return ["no elements (panels): expected a Grafana v2 dashboard"]
    titles = panel_titles(dashboard)

    placed = set(layout_references(dashboard.get("layout", {})))
    for name in sorted(placed - elements.keys()):
        problems.append(f"layout places {name!r}, which is not in elements")
    for name in sorted(elements.keys() - placed):
        problems.append(f"panel {titles[name]!r} ({name}) is not placed in the layout")

    for name, element in sorted(elements.items()):
        data = element.get("spec", {}).get("data", {}).get("spec", {})
        for transformation in data.get("transformations", []):
            if (
                not isinstance(transformation, dict)
                or transformation.get("kind") != "Transformation"
                or not transformation.get("group")
            ):
                problems.append(
                    f"panel {titles[name]!r}: transformation {transformation!r} must look like "
                    '{"kind": "Transformation", "group": "<id>", "spec": {"options": {...}}}'
                )
    return problems


def is_known(name: str, known: set[str]) -> bool:
    if name in known:
        return True
    return any(name.endswith(suffix) and name[: -len(suffix)] in known for suffix in SERIES_SUFFIXES)


def check(dashboard_path: Path, metrics_dir: Path) -> list[str]:
    try:
        dashboard = json.loads(dashboard_path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as err:
        return [f"{dashboard_path}: not valid JSON: {err}"]

    known = defined_metrics(metrics_dir)
    if not known:
        return [f"{metrics_dir}: no tautulli_* metric found in the Go sources"]

    titles = panel_titles(dashboard)
    found = list(queries(dashboard))
    if not found:
        return [f"{dashboard_path}: no panel query found"]

    problems = structure_problems(dashboard)
    for where, expr in found:
        match = re.match(r"\$\.elements\.([^.]+)\.", where)
        panel = titles.get(match.group(1), where) if match else where
        for name in sorted(set(METRIC.findall(expr))):
            if not is_known(name, known):
                problems.append(f"panel {panel!r}: unknown metric {name} in {expr!r}")
    return problems


def main(argv: list[str]) -> int:
    dashboard_path = Path(argv[1]) if len(argv) > 1 else ROOT / "grafana-dashboard.json"
    metrics_dir = Path(argv[2]) if len(argv) > 2 else ROOT / "internal" / "metrics"
    problems = check(dashboard_path, metrics_dir)
    for problem in problems:
        print(f"❌ {problem}")
    if problems:
        return 1
    print(f"✅ {dashboard_path.name}: valid layout and transformations, every queried metric exists")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
