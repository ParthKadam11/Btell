"""Print compact, read-only summaries of the matrix and archived telemetry."""

import argparse
import collections
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
NOISE = re.compile(
    r"(^|\.)(user\.|host\.|os\.|process\.|session\.id$|terminal\.|telemetry\.sdk|"
    r"service\.instance|installation|organization|account|email)|"
    r"(^|_)(user_email|user_id|user_account_uuid|organization_id|installation_id)$",
    re.I,
)


def read_text(path):
    data = Path(path).read_bytes()
    if data.startswith((b"\xff\xfe", b"\xfe\xff")):
        return data.decode("utf-16")
    return data.decode("utf-8-sig")


def documents(text):
    decoder = json.JSONDecoder()
    pos = 0
    while pos < len(text):
        while pos < len(text) and text[pos].isspace():
            pos += 1
        if pos >= len(text):
            break
        try:
            value, pos = decoder.raw_decode(text, pos)
        except json.JSONDecodeError:
            end = text.find("\n", pos)
            pos = len(text) if end < 0 else end + 1
            continue
        yield value


def value_of(value):
    if not isinstance(value, dict):
        return value
    if "arrayValue" in value:
        return [value_of(v) for v in value["arrayValue"].get("values", [])]
    if "kvlistValue" in value:
        return attrs_of(value["kvlistValue"].get("values", []))
    for key in ("stringValue", "intValue", "boolValue", "doubleValue", "bytesValue"):
        if key in value:
            return value[key]
    return value


def attrs_of(attrs):
    if isinstance(attrs, dict):
        return attrs
    return {a.get("key", ""): value_of(a.get("value", {})) for a in attrs or []}


def records(path):
    for doc in documents(read_text(path)):
        if not isinstance(doc, dict):
            continue
        for resource in doc.get("resourceSpans", []):
            for scope in resource.get("scopeSpans", []):
                for span in scope.get("spans", []):
                    yield "span", span
        for resource in doc.get("resourceLogs", []):
            for scope in resource.get("scopeLogs", []):
                for log in scope.get("logRecords", []):
                    yield "log", log
        for resource in doc.get("resourceMetrics", []):
            for scope in resource.get("scopeMetrics", []):
                for metric in scope.get("metrics", []):
                    yield "metric", metric
        if doc.get("name") and not any(
            k in doc for k in ("resourceSpans", "resourceLogs", "resourceMetrics")
        ):
            kind = "metric" if "dataPoints" in doc or "descriptor" in doc else "span"
            yield kind, doc


def short(value, limit):
    text = value if isinstance(value, str) else json.dumps(value, ensure_ascii=False, separators=(",", ":"))
    text = text.replace("\r", " ").replace("\n", " ")
    return text if len(text) <= limit else text[: limit - 1] + "…"


def show_matrix(args):
    payload = json.loads(read_text(ROOT / "site" / "results.json"))
    rows = payload["results"] if isinstance(payload, dict) else payload
    if isinstance(payload, dict) and payload.get("checks_version"):
        print("checks_version: " + payload["checks_version"])
    agents = list(dict.fromkeys(r["agent"] for r in rows))
    if args.details:
        for row in rows:
            if args.pending and row["verdict"] != "NOT-EVALUATED":
                continue
            if args.filter and args.filter.lower() not in json.dumps(row).lower():
                continue
            print(f'{row["agent"]} | {row["check"]} | {row["verdict"]} | {row.get("reason", "")} | {row.get("capture", "")}')
    else:
        print("check | " + " | ".join(agents))
        for check in dict.fromkeys(r["check"] for r in rows):
            cells = {r["agent"]: r["verdict"] for r in rows if r["check"] == check}
            if args.pending and "NOT-EVALUATED" not in cells.values():
                continue
            if args.filter and args.filter.lower() not in check.lower():
                continue
            print(check + " | " + " | ".join(cells.get(a, "-") for a in agents))
    counts = collections.Counter(r["verdict"] for r in rows)
    print("totals: " + ", ".join(f"{k}={v}" for k, v in sorted(counts.items())))


def show_capture(args):
    path = Path(args.path)
    if not path.exists():
        path = ROOT / args.path
    groups = {}
    total = 0
    for kind, rec in records(path):
        attrs = attrs_of(rec.get("attributes"))
        name = rec.get("name") or attrs.get("event.name") or value_of(rec.get("body", "")) or kind
        if kind == "metric" and "descriptor" in rec:
            name = rec["descriptor"].get("name", name)
        key = f"{kind}:{name}"
        if kind == "log" and attrs.get("event.kind"):
            key += ":" + str(attrs["event.kind"])
        if args.filter:
            haystack = key + " " + json.dumps(rec, ensure_ascii=False)
            if not re.search(args.filter, haystack, re.I):
                continue
        total += 1
        group = groups.setdefault(key, {"count": 0, "attrs": {}, "links": []})
        group["count"] += 1
        for attr, value in attrs.items():
            if not args.all and NOISE.search(attr):
                continue
            if args.attrs and not re.search(args.attrs, attr, re.I):
                continue
            values = group["attrs"].setdefault(attr, [])
            rendered = short(value, args.width)
            if rendered not in values:
                values.append(rendered)
        if args.links:
            link = {
                k: rec[k]
                for k in ("traceId", "spanId", "parentSpanId", "links")
                if rec.get(k)
            }
            if link:
                group["links"].append(link)
        for event in rec.get("events", []) or []:
            event_name = "event:" + str(event.get("name", ""))
            values = group["attrs"].setdefault(event_name, [])
            rendered = short(attrs_of(event.get("attributes")), args.width)
            if rendered not in values:
                values.append(rendered)

    print(f"{path.name}: {path.stat().st_size} bytes, {total} matching records")
    items = list(groups.items())
    for key, group in items[: args.limit]:
        if args.names:
            print(f'{key} x{group["count"]}')
            continue
        parts = []
        for attr, values in sorted(group["attrs"].items()):
            rendered = ", ".join(values[:3])
            if len(values) > 3:
                rendered += f", …(+{len(values) - 3})"
            parts.append(f"{attr}={rendered}")
        print(f'{key} x{group["count"]}: ' + "; ".join(parts))
        for link in group["links"]:
            print("  " + json.dumps(link, separators=(",", ":")))
    if len(items) > args.limit:
        print(f"… {len(items) - args.limit} more groups; use --filter or --limit")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)
    matrix = sub.add_parser("matrix", help="summarize site/results.json")
    matrix.add_argument("--pending", action="store_true", help="only unevaluated rows")
    matrix.add_argument("--details", action="store_true", help="include reasons and capture paths")
    matrix.add_argument("--filter", default="")
    matrix.set_defaults(func=show_matrix)
    capture = sub.add_parser("capture", help="group telemetry records by event name")
    capture.add_argument("path")
    capture.add_argument("--filter", default="", help="regex over record names and contents")
    capture.add_argument("--attrs", default="", help="regex selecting attribute names")
    capture.add_argument("--names", action="store_true", help="only print record names and counts")
    capture.add_argument("--all", action="store_true", help="include host, user, and process attributes")
    capture.add_argument("--links", action="store_true", help="include trace and span identifiers")
    capture.add_argument("--limit", type=int, default=30)
    capture.add_argument("--width", type=int, default=100)
    capture.set_defaults(func=show_capture)
    args = parser.parse_args()
    args.func(args)


if __name__ == "__main__":
    main()
