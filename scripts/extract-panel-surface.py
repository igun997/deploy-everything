#!/usr/bin/env python3
"""Extract the Easypanel backend route surface from a bundled backend.js.

Usage: epsurface.py <path-to-backend.js> <out.json>
"""
import json
import re
import sys


def load(path):
    return open(path, encoding="utf8", errors="replace").read()


def match_block(src, open_idx):
    """Brace-match starting at src[open_idx] which must be one of {[("""
    pairs = {"{": "}", "[": "]", "(": ")"}
    assert src[open_idx] in pairs, src[open_idx]
    depth = 0
    instr = None
    esc = False
    i = open_idx
    while i < len(src):
        c = src[i]
        if instr:
            if esc:
                esc = False
            elif c == "\\":
                esc = True
            elif c == instr:
                instr = None
        else:
            if c in "\"'`":
                instr = c
            elif c in "{[(":
                depth += 1
            elif c in "}])":
                depth -= 1
                if depth == 0:
                    return src[open_idx : i + 1], i + 1
        i += 1
    raise ValueError("unbalanced")


def find_var_object(src, name):
    m = re.search(r"(?:^|[;\s,{])var\s+" + re.escape(name) + r"\s*=\s*\{", src)
    if not m:
        m = re.search(r"(?:^|[;\s,{])" + re.escape(name) + r"\s*=\s*\{", src)
    if not m:
        return None
    body, _ = match_block(src, m.end() - 1)
    return body


def top_level_entries(obj_src):
    """Yield (key, value_source) for a top-level object literal."""
    assert obj_src[0] == "{"
    i = 1
    depth = 0
    instr = None
    esc = False
    entries = []
    key = None
    val_start = None
    while i < len(obj_src):
        c = obj_src[i]
        if instr:
            if esc:
                esc = False
            elif c == "\\":
                esc = True
            elif c == instr:
                instr = None
            i += 1
            continue
        if c in "\"'`":
            instr = c
            i += 1
            continue
        if c in "{[(":
            depth += 1
            i += 1
            continue
        if c in "}])":
            depth -= 1
            if depth < 0:  # closing brace of obj
                if key is not None:
                    entries.append((key, obj_src[val_start:i]))
                break
            i += 1
            continue
        if depth == 0:
            if c == ",":
                if key is not None:
                    entries.append((key, obj_src[val_start:i]))
                    key = None
                i += 1
                continue
            m = re.match(r'(?:"([^"]+)"|([A-Za-z_$][\w$]*))\s*:', obj_src[i:])
            if m and key is None:
                key = m.group(1) or m.group(2)
                val_start = i + m.end()
                i += m.end()
                continue
        i += 1
    return entries


def find_root_router(src):
    """Root router: object literal containing logs: and services:{app:...}."""
    for m in re.finditer(r"\bvar\s+([A-Za-z_$][\w$]*)\s*=\s*\{", src):
        start = m.end() - 1
        head = src[start : start + 700]
        if "logs:" in head and "services:{" in head and "projects:" in head:
            body, _ = match_block(src, start)
            return m.group(1), body
    return None, None


SCHEMA_ALIAS = {}


def resolve_schema(src, expr, depth=0):
    """Best-effort: return a normalised description of an input schema expr."""
    expr = expr.strip()
    if depth > 3:
        return expr[:200]
    m = re.match(r"^([A-Za-z_$][\w$]*)$", expr)
    if m:
        name = m.group(1)
        mm = re.search(r"(?:^|[;\s,{])var\s+" + re.escape(name) + r"\s*=\s*", src)
        if mm:
            tail = src[mm.end() : mm.end() + 4000]
            return resolve_schema(src, tail.split(";var ")[0], depth + 1)
        return name
    return expr[:400]


def schema_fields(schema_src):
    """Pull top-level field names + required/optional from a g.object({...})."""
    i = schema_src.find("g.object(")
    if i < 0:
        i = schema_src.find(".object(")
        if i < 0:
            return None
    open_paren = schema_src.index("(", i)
    inner, _ = match_block(schema_src, open_paren)
    inner = inner[1:-1].strip()
    if not inner.startswith("{"):
        return None
    fields = {}
    for k, v in top_level_entries(inner):
        optional = ".optional()" in v or ".default(" in v
        default = None
        dm = re.search(r"\.default\(([^)]*)\)", v)
        if dm:
            default = dm.group(1)
        fields[k] = {
            "optional": optional,
            "default": default,
            "expr": re.sub(r"\s+", "", v)[:120],
        }
    return fields


def main():
    src = load(sys.argv[1])
    out = {"routers": {}, "procedures": {}}
    root_name, root = find_root_router(src)
    out["rootRouterVar"] = root_name
    if not root:
        print("root router not found", file=sys.stderr)
        sys.exit(1)

    def walk(prefix, obj_src):
        for key, val in top_level_entries(obj_src):
            val = val.strip()
            if val.startswith("{"):
                walk(prefix + [key], val)
                continue
            m = re.match(r"^([A-Za-z_$][\w$]*)$", val)
            if m:
                sub = find_var_object(src, m.group(1))
                if sub:
                    walk(prefix + [key], sub)
                    continue
            out["routers"].setdefault(".".join(prefix), []).append(key)

    # root maps routerName -> var; walk it
    for key, val in top_level_entries(root):
        val = val.strip()
        if val.startswith("{"):
            walk([key], val)
        else:
            m = re.match(r"^([A-Za-z_$][\w$]*)$", val)
            sub = find_var_object(src, m.group(1)) if m else None
            if sub:
                walk([key], sub)
            else:
                out["routers"].setdefault(key, [])

    # For every router path, re-resolve to grab per-procedure metadata
    def procs_of(path):
        # walk down from root following path
        cur = root
        for seg in path.split("."):
            ent = dict(top_level_entries(cur))
            v = ent[seg].strip()
            if v.startswith("{"):
                cur = v
            else:
                cur = find_var_object(src, re.match(r"^([A-Za-z_$][\w$]*)$", v).group(1))
        return top_level_entries(cur)

    for rpath in list(out["routers"].keys()):
        try:
            entries = procs_of(rpath)
        except Exception as e:  # noqa: BLE001
            print(f"skip {rpath}: {e}", file=sys.stderr)
            continue
        for name, body in entries:
            full = f"{rpath}.{name}"
            meta = {}
            om = re.search(r'operationId:"([^"]+)"', body)
            km = re.search(r'kind:"([^"]+)"', body)
            meta["operationId"] = om.group(1) if om else None
            meta["kind"] = km.group(1) if km else None
            meta["destructive"] = "destructive:!0" in body
            im = re.search(r"\.input\(", body)
            if im:
                inner, _ = match_block(body, body.index("(", im.start() + 6))
                expr = inner[1:-1]
                resolved = resolve_schema(src, expr)
                meta["inputExpr"] = re.sub(r"\s+", "", expr)[:120]
                meta["fields"] = schema_fields(resolved) or schema_fields(expr)
            else:
                meta["inputExpr"] = None
                meta["fields"] = None
            out["procedures"][full] = meta

    json.dump(out, open(sys.argv[2], "w"), indent=1, sort_keys=True)
    print(
        f"{sys.argv[1]}: routers={len(out['routers'])} procedures={len(out['procedures'])}"
    )


if __name__ == "__main__":
    main()
