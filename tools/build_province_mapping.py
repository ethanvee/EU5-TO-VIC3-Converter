"""Build data/province_mapping.txt from the official EU5ToVic3 province mapping
(hand-checked, ParadoxGameConverters, MIT licence) and this converter's own
automatic map overlap (province_mapping_auto.txt, from generate_map_mapping.py).

    python build_province_mapping.py <data folder> <Victoria 3 folder> <EU5 folder>

For every Victoria 3 province:
  * official links decide WHICH EU5 locations it gets;
  * the automatic pixel overlap decides how its people are SHARED between them
    (equal shares when the maps don't overlap there);
  * provinces the official table does not cover keep the automatic result.
EU5 land locations missing from the official table (new or renamed in a newer
EU5 version) are added to the province they overlap most, so no people are lost.
"""
import os, re, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from mapcommon import v3_states, eu5_locations, WATER, read_text

def main(data, vic3, eu5):
    states, _ = v3_states(os.path.join(vic3, "game"))
    land = [p for ps in states.values() for p in ps]
    cols, topo = eu5_locations(os.path.join(eu5, "game"))
    landE = {n for n in cols if topo.get(n) and topo[n] not in WATER}
    auto, area = {}, {}
    for line in open(os.path.join(data, "province_mapping_auto.txt"), encoding="utf-8"):
        if line.startswith("#") or not line.strip():
            continue
        f = line.split()
        area[f[0]] = int(f[1])
        auto[f[0]] = {n: float(s) for n, s in (x.rsplit(":", 1) for x in f[2:])}
    t = read_text(os.path.join(data, "official", "province_mappings.txt"))
    t = re.sub(r"#[^\n]*", "", t)
    t = t[t.index("{", t.index("0.0.0")) + 1:] if "0.0.0" in t else t
    official = {}
    for body in re.findall(r"link\s*=\s*\{([^}]*)\}", t):
        eu = [e for e in re.findall(r"eu5\s*=\s*([A-Za-z0-9_\-]+)", body) if e in landE]
        vv = [("x" + v[1:].upper()) for v in re.findall(r"vic3\s*=\s*(x[0-9A-Fa-f]{6})", body)]
        for v in vv:
            official.setdefault(v, set()).update(eu)
    covered = set().union(*official.values()) if official else set()
    out, src = {}, {"official": 0, "auto": 0}
    for p in land:
        locs = official.get(p)
        if locs:
            a = {n: s for n, s in auto.get(p, {}).items() if n in locs}
            if not a:
                a = {n: 1.0 for n in locs}
            out[p] = a
            src["official"] += 1
        else:
            out[p] = dict(auto.get(p, {}))
            src["auto"] += 1
    # EU5 land locations the official table lacks: put them where they overlap most
    best = {}
    for p, sh in auto.items():
        for n, s in sh.items():
            if n not in covered:
                w = s * area.get(p, 1)
                if n not in best or w > best[n][1]:
                    best[n] = (p, w)
    added = 0
    for n, (p, w) in best.items():
        if p in out and n not in out[p]:
            out[p][n] = max(auto[p][n], 0.05)
            added += 1
    # EU5 land locations on neither table (tiny islands, new locations): join the
    # province of the nearest EU5 location that is mapped, so their people are kept
    inmap = set()
    for sh in out.values():
        inmap.update(sh)
    missing = sorted(landE - inmap)
    if missing:
        import numpy as np
        from mapcommon import read_rgb_packed
        eimg = read_rgb_packed(os.path.join(eu5, "game", "in_game", "map_data", "locations.png"))
        H, W = eimg.shape
        small = eimg[::4, ::4]
        ys, xs = np.mgrid[0:small.shape[0], 0:small.shape[1]]
        flat = small.ravel()
        uniq, inv = np.unique(flat, return_inverse=True)
        cnt = np.bincount(inv).astype(float)
        cx = np.bincount(inv, weights=xs.ravel()) / np.maximum(cnt, 1)
        cy = np.bincount(inv, weights=ys.ravel()) / np.maximum(cnt, 1)
        cen = {int(c): (cx[i], cy[i]) for i, c in enumerate(uniq.tolist())}
        mapped_names = [n for n in inmap if cols.get(n) in cen]
        mx = np.array([cen[cols[n]][0] for n in mapped_names]); my = np.array([cen[cols[n]][1] for n in mapped_names])
        home = {}
        for p, sh in out.items():
            for n, s in sh.items():
                w = s * area.get(p, 1)
                if n not in home or w > home[n][1]:
                    home[n] = (p, w)
        joined = 0
        for n in missing:
            if cols.get(n) not in cen:
                continue
            x, y = cen[cols[n]]
            dx = np.abs(mx - x); dx = np.minimum(dx, small.shape[1] - dx)
            near = mapped_names[int(np.argmin(dx * dx + (my - y) ** 2))]
            p = home[near][0]
            out[p][n] = 0.02
            joined += 1
        print("%d EU5 land locations on neither table joined their nearest mapped neighbour's province" % joined)

    with open(os.path.join(data, "province_mapping.txt"), "w", encoding="utf-8", newline="\n") as f:
        f.write("# V3 province, its size in map pixels, then the EU5 locations under it with their share of the province.\n")
        f.write("# Built by tools/build_province_mapping.py from data/official/province_mappings.txt (ParadoxGameConverters\n")
        f.write("# EU5ToVic3, MIT licence) and province_mapping_auto.txt (tools/generate_map_mapping.py).\n")
        for p in land:
            sh = out[p]
            tot = sum(sh.values()) or 1
            parts = " ".join("%s:%.4f" % (n, s / tot) for n, s in sorted(sh.items(), key=lambda kv: -kv[1]))
            f.write("%s %d %s\n" % (p, area.get(p, 0), parts))
    print("provinces from the official table: %d, automatic: %d; %d extra EU5 locations added" % (src["official"], src["auto"], added))


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    main(*sys.argv[1:])
