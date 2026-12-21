"""Generate the converter's map tables from both games' map files.

    python generate_map_mapping.py <Victoria 3 folder> <EU5 folder> <output data folder>

Writes (into the output folder):
  province_mapping_auto.txt xRRGGBB <pixels> <eu5_location>:<share> ...   (every V3 land province)
  province_adjacency.txt xRRGGBB = <neighbouring land provinces>
  coastal_provinces.txt  xRRGGBB ...   (land provinces that border a sea zone, lakes don't count)
  state_positions.txt    STATE_X = <x> <y>   (centre of the state on the V3 map, pixels)

How: both games draw the same world, but with different projections. The tool
builds a land mask for each map, fits a smooth global warp from the V3 map onto
the EU5 map (horizontal shift/scale, cubic in latitude), refines it with an
optical-flow pass on the coastlines, and then counts, for every V3 land pixel,
which EU5 location lies under it. No hand-made table is involved.
"""
import os, sys, time
import numpy as np
import cv2
from scipy.optimize import minimize
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from mapcommon import read_rgb_packed, v3_states, eu5_locations, hexcol, WATER

def log(*a):
    print("[%6.1fs]" % (time.time() - T0), *a, flush=True)

def fit_global(A, B):
    """A: V3 land mask, B: EU5 land mask (float32 0..1, any size). Returns 6 params."""
    W = 1024
    a = cv2.GaussianBlur(cv2.resize(A, (W, int(W * A.shape[0] / A.shape[1])), interpolation=cv2.INTER_AREA), (0, 0), 2)
    b = cv2.GaussianBlur(cv2.resize(B, (W, int(W * B.shape[0] / B.shape[1])), interpolation=cv2.INTER_AREA), (0, 0), 2)
    h, w = a.shape
    ys, xs = np.mgrid[0:h, 0:w].astype(np.float32)
    u, v = xs / w, ys / h
    def warp(p):
        sx, ox, a1, a2, a3, a4 = p
        X = (((sx * u + ox) % 1.0) * b.shape[1]).astype(np.float32)
        Y = ((a1 + a2 * v + a3 * v * v + a4 * v ** 3) * b.shape[0]).astype(np.float32)
        return cv2.remap(b, X, Y, cv2.INTER_LINEAR, borderMode=cv2.BORDER_CONSTANT, borderValue=0)
    loss = lambda p: float(((warp(p) - a) ** 2).mean())
    best = None
    for ox in np.linspace(-0.08, 0.08, 17):
        for a1 in (0.0, 0.03, 0.06, 0.1):
            for a2 in (0.7, 0.8, 0.9, 1.0):
                p = [1.0, ox, a1, a2, 0, 0]
                l = loss(p)
                if best is None or l < best[0]:
                    best = (l, p)
    r = minimize(loss, best[1], method="Nelder-Mead", options={"maxiter": 4000, "xatol": 1e-6, "fatol": 1e-8})
    return r.x

def soft(m):
    d_in = cv2.distanceTransform((m > 127).astype(np.uint8), cv2.DIST_L2, 5)
    d_out = cv2.distanceTransform((m <= 127).astype(np.uint8), cv2.DIST_L2, 5)
    return ((np.clip(d_in - d_out, -40, 40) + 40) * 255 / 80).astype(np.uint8)

def main(vic3, eu5, out):
    vg, eg = os.path.join(vic3, "game"), os.path.join(eu5, "game")
    os.makedirs(out, exist_ok=True)
    states, seas = v3_states(vg)
    land = {p for ps in states.values() for p in ps}
    vimg = read_rgb_packed(os.path.join(vg, "map_data", "provinces.png"))
    H, W = vimg.shape
    landcols = np.array(sorted(hexcol(p) for p in land), dtype=np.int32)
    vmask = np.isin(vimg, landcols)
    log("Victoria 3: %d land states, %d land provinces, map %dx%d" % (len(states), len(land), W, H))

    cols, topo = eu5_locations(eg)
    name_of = {c: n for n, c in cols.items()}
    landE = {n for n in cols if n in topo and topo[n] not in WATER}
    eimg = read_rgb_packed(os.path.join(eg, "in_game", "map_data", "locations.png"))
    EH, EW = eimg.shape
    emask = np.isin(eimg, np.array(sorted(cols[n] for n in landE), dtype=np.int32))
    log("EU5: %d locations (%d land), map %dx%d" % (len(cols), len(landE), EW, EH))

    A8 = (vmask * 255).astype(np.uint8)
    B8 = (emask * 255).astype(np.uint8)
    p = fit_global(A8.astype(np.float32) / 255, B8.astype(np.float32) / 255)
    log("global warp", np.round(p, 5))

    # refine on a half-size grid with optical flow on the coastlines
    gw, gh = W // 2, H // 2
    A = cv2.resize(A8, (gw, gh), interpolation=cv2.INTER_AREA)
    ys, xs = np.mgrid[0:gh, 0:gw].astype(np.float32)
    u, v = (xs + 0.5) / gw, (ys + 0.5) / gh
    sx, ox, a1, a2, a3, a4 = p
    GX = (((sx * u + ox) % 1.0) * EW).astype(np.float32)
    GY = ((a1 + a2 * v + a3 * v * v + a4 * v ** 3) * EH).astype(np.float32)
    Bw = cv2.remap(B8, GX, GY, cv2.INTER_LINEAR, borderMode=cv2.BORDER_CONSTANT, borderValue=0)
    dis = cv2.DISOpticalFlow_create(cv2.DISOPTICAL_FLOW_PRESET_MEDIUM)
    dis.setFinestScale(1)
    flow = dis.calc(soft(A), soft(Bw), None)
    for k in (0, 1):
        flow[..., k] = cv2.GaussianBlur(flow[..., k], (0, 0), 6)
    FX = (GX + flow[..., 0] * (EW / gw * sx)).astype(np.float32)
    FY = (GY + flow[..., 1] * np.gradient(GY, axis=0)).astype(np.float32)
    def iou(m):
        i = ((m > 127) & (A > 127)).sum(); un = ((m > 127) | (A > 127)).sum(); return i / un
    log("coastline match: global %.4f, refined %.4f" % (iou(Bw), iou(cv2.remap(B8, FX, FY, cv2.INTER_LINEAR))))

    # full resolution: EU5 location under every V3 land pixel
    FXf = np.mod(cv2.resize(FX, (W, H), interpolation=cv2.INTER_LINEAR), EW).astype(np.float32)
    FYf = np.clip(cv2.resize(FY, (W, H), interpolation=cv2.INTER_LINEAR), 0, EH - 1).astype(np.float32)
    ebgr = np.dstack([(eimg & 255).astype(np.uint8), ((eimg >> 8) & 255).astype(np.uint8), ((eimg >> 16) & 255).astype(np.uint8)])
    under = cv2.remap(ebgr, FXf, FYf, cv2.INTER_NEAREST)
    under = (under[:, :, 2].astype(np.int64) << 16) | (under[:, :, 1].astype(np.int64) << 8) | under[:, :, 0].astype(np.int64)
    sel = vmask
    keys = (vimg[sel].astype(np.int64) << 24) | under[sel]
    uk, cnt = np.unique(keys, return_counts=True)
    landEcol = {cols[n] for n in landE}
    links, area = {}, {}
    for k, n in zip(uk.tolist(), cnt.tolist()):
        pc, ec = k >> 24, k & 0xFFFFFF
        area[pc] = area.get(pc, 0) + n
        if ec in landEcol:
            links.setdefault(pc, {})
            links[pc][name_of[ec]] = links[pc].get(name_of[ec], 0) + n
    # provinces that fall entirely on EU5 water: nearest EU5 land location
    missing = [hexcol(pp) for pp in land if hexcol(pp) not in links]
    if missing:
        lab = np.zeros(emask.shape, np.uint8); lab[~emask] = 1
        small = cv2.resize(lab, (EW // 4, EH // 4), interpolation=cv2.INTER_NEAREST)
        _, labels = cv2.distanceTransformWithLabels(small, cv2.DIST_L2, 5, labelType=cv2.DIST_LABEL_PIXEL)
        # map label -> a land pixel position
        zy, zx = np.where(small == 0)
        lab_at = np.zeros(labels.max() + 1, np.int64); lab_at[labels[zy, zx]] = zy * small.shape[1] + zx
        ys_, xs_ = np.nonzero(sel)
        pix = vimg[ys_, xs_]
        for pc in missing:
            m = pix == pc
            if not m.any():
                continue
            cy, cx = int(ys_[m].mean()), int(xs_[m].mean())
            ex, ey = int(FXf[cy, cx]) // 4, int(FYf[cy, cx]) // 4
            ex, ey = min(ex, small.shape[1] - 1), min(ey, small.shape[0] - 1)
            idx = lab_at[labels[ey, ex]]
            ly, lx = divmod(int(idx), small.shape[1])
            ec = int(eimg[ly * 4, lx * 4])
            if ec in name_of and name_of[ec] in landE:
                links[pc] = {name_of[ec]: 1}
        log("%d V3 provinces lie on EU5 water; given the nearest EU5 land location" % len(missing))

    with open(os.path.join(out, "province_mapping_auto.txt"), "w", encoding="utf-8", newline="\n") as f:
        f.write("# V3 province, its size in map pixels, then the EU5 locations under it with their share.\n")
        f.write("# Generated by tools/generate_map_mapping.py - do not edit by hand (use province_overrides).\n")
        for st, ps in states.items():
            for pp in ps:
                pc = hexcol(pp)
                l = links.get(pc, {})
                tot = sum(l.values()) or 1
                parts = " ".join("%s:%.4f" % (n, c / tot) for n, c in sorted(l.items(), key=lambda kv: -kv[1]) if c / tot >= 0.005 or len(l) == 1)
                f.write("%s %d %s\n" % (pp, area.get(pc, 0), parts))
    log("wrote province_mapping_auto.txt")

    # adjacency between land provinces (4-neighbour, with horizontal wrap)
    pairs = set()
    for a_, b_ in ((vimg[:, :-1], vimg[:, 1:]), (vimg[:-1, :], vimg[1:, :]), (vimg[:, -1:], vimg[:, :1])):
        m = (a_ != b_) & np.isin(a_, landcols) & np.isin(b_, landcols)
        k = np.unique((a_[m].astype(np.int64) << 24) | b_[m])
        for x in k.tolist():
            p1, p2 = x >> 24, x & 0xFFFFFF
            pairs.add((p1, p2)); pairs.add((p2, p1))
    nb = {}
    for p1, p2 in pairs:
        nb.setdefault(p1, set()).add(p2)
    with open(os.path.join(out, "province_adjacency.txt"), "w", encoding="utf-8", newline="\n") as f:
        f.write("# Neighbouring V3 land provinces (generated by tools/generate_map_mapping.py)\n")
        for st, ps in states.items():
            for pp in ps:
                n = sorted("x%06X" % q for q in nb.get(hexcol(pp), ()))
                f.write("%s = %s\n" % (pp, " ".join(n)))
    log("wrote province_adjacency.txt (%d links)" % (len(pairs) // 2))

    # land provinces that border a sea zone (4-neighbour, with horizontal wrap)
    seacols = np.array(sorted(hexcol(p) for p in seas), dtype=np.int32)
    coast = set()
    for a_, b_ in ((vimg[:, :-1], vimg[:, 1:]), (vimg[:-1, :], vimg[1:, :]), (vimg[:, -1:], vimg[:, :1])):
        for l_, s_ in ((a_, b_), (b_, a_)):
            coast.update(np.unique(l_[np.isin(l_, landcols) & np.isin(s_, seacols)]).tolist())
    ids = ["x%06X" % p for p in sorted(coast)]
    with open(os.path.join(out, "coastal_provinces.txt"), "w", encoding="utf-8", newline="\n") as f:
        f.write("# V3 land provinces that border a sea zone (generated by tools/generate_map_mapping.py)\n")
        for i in range(0, len(ids), 16):
            f.write(" ".join(ids[i:i + 16]) + "\n")
    log("wrote coastal_provinces.txt (%d provinces)" % len(ids))

    # state centres: one bincount over all land pixels
    ys_, xs_ = np.nonzero(vmask)
    pix = vimg[ys_, xs_]
    uniq, inv = np.unique(pix, return_inverse=True)
    cnt = np.bincount(inv).astype(np.float64)
    sumx = np.bincount(inv, weights=xs_).astype(np.float64)
    sumy = np.bincount(inv, weights=ys_).astype(np.float64)
    pos = {int(c): i for i, c in enumerate(uniq.tolist())}
    with open(os.path.join(out, "state_positions.txt"), "w", encoding="utf-8", newline="\n") as f:
        f.write("# Centre of every V3 state on the V3 map, in pixels (generated)\n")
        for st, ps in states.items():
            n = sx_ = sy_ = 0.0
            for pp in ps:
                i = pos.get(hexcol(pp))
                if i is not None:
                    n += cnt[i]; sx_ += sumx[i]; sy_ += sumy[i]
            if n:
                f.write("%s = %.0f %.0f\n" % (st, sx_ / n, sy_ / n))
    log("wrote state_positions.txt")

if __name__ == "__main__":
    T0 = time.time()
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    main(*sys.argv[1:])
