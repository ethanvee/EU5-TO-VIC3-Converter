"""Shared helpers for the map tools: read both games' province/location maps."""
import os, re, glob
import numpy as np
import cv2

def read_rgb_packed(path):
    """Image as int32 array of 0xRRGGBB."""
    im = cv2.imread(path, cv2.IMREAD_COLOR)  # BGR uint8
    if im is None:
        raise SystemExit("cannot read " + path)
    return (im[:, :, 2].astype(np.int32) << 16) | (im[:, :, 1].astype(np.int32) << 8) | im[:, :, 0].astype(np.int32)

def read_text(p):
    with open(p, encoding="utf-8-sig", errors="replace") as f:
        return f.read()

def strip_comments(t):
    return re.sub(r"#[^\n]*", "", t)

# ---------------- Victoria 3 ----------------
def v3_states(vic3_game):
    """{state: [province ids 'xRRGGBB']}, land only, in file order; plus sea province set."""
    states, seas = {}, set()
    for f in sorted(glob.glob(os.path.join(vic3_game, "map_data", "state_regions", "*.txt"))):
        t = strip_comments(read_text(f))
        for m in re.finditer(r"(STATE_[A-Za-z0-9_]+)\s*=\s*\{", t):
            # provinces = { ... } inside this state block
            start = m.end()
            depth, i = 1, start
            while depth and i < len(t):
                if t[i] == "{": depth += 1
                elif t[i] == "}": depth -= 1
                i += 1
            body = t[start:i]
            pm = re.search(r"provinces\s*=\s*\{([^}]*)\}", body)
            provs = re.findall(r"x[0-9A-Fa-f]{6}", pm.group(1)) if pm else []
            provs = [p.upper().replace("X", "x", 1) for p in provs]
            if os.path.basename(f).startswith("99_"):
                seas.update(provs)
            else:
                states[m.group(1)] = provs
    return states, seas

def v3_lakes(vic3_game):
    t = strip_comments(read_text(os.path.join(vic3_game, "map_data", "default.map")))
    out = set()
    for key in ("lakes", "sea_starts"):
        m = re.search(key + r"\s*=\s*(?:LIST\s*)?\{([^}]*)\}", t)
        if m:
            out.update(p.upper().replace("X", "x", 1) for p in re.findall(r"x[0-9A-Fa-f]{6}", m.group(1)))
    return out

def hexcol(s):
    return int(s[1:], 16)

# ---------------- EU5 ----------------
WATER = {"coastal_ocean", "deep_ocean", "ocean", "inland_sea", "lakes", "high_lakes", "narrows", "atoll", "ocean_wasteland"}

def eu5_locations(eu5_game):
    """{name: color int}, {name: topography}."""
    md = os.path.join(eu5_game, "in_game", "map_data")
    cols = {}
    for f in sorted(glob.glob(os.path.join(md, "named_locations", "*.txt"))):
        for m in re.finditer(r"^\s*([A-Za-z0-9_\-]+)\s*=\s*\"?([0-9A-Fa-f]{6})\"?", strip_comments(read_text(f)), re.M):
            cols[m.group(1)] = int(m.group(2), 16)
    topo = {}
    for m in re.finditer(r"^\s*(?:\d+:)?([A-Za-z0-9_\-]+)\s*=\s*\{[^}]*?topography\s*=\s*([a-z_]+)", read_text(os.path.join(md, "location_templates.txt")), re.M):
        topo[m.group(1)] = m.group(2)
    return cols, topo
