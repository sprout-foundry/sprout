#!/usr/bin/env python3
"""Graft a vision tower into a text-only export of the same model.

The sprout-tuned qwen3.5-9b export dropped the vision tower. Training only
touches the text model, so the stock checkpoint's tower is the right one.
Copies every vision_tower.* tensor from the stock weights into a new
safetensors beside the tuned tensors, and writes a new model directory.

  python3 graft_tower.py <stock_dir> <tuned_dir> <out_dir>
"""
import json
import os
import shutil
import struct
import sys

ELEM = {"BF16": 2, "F16": 2, "F32": 4, "U32": 4, "I32": 4, "I64": 8}


def read_header(path):
    with open(path, "rb") as f:
        n = struct.unpack("<Q", f.read(8))[0]
        return json.loads(f.read(n)), 8 + n


def tensors(dirpath):
    """Yield (name, dtype, shape, file, data_start, nbytes) for every tensor."""
    for fn in sorted(f for f in os.listdir(dirpath) if f.endswith(".safetensors")):
        path = os.path.join(dirpath, fn)
        header, data_base = read_header(path)
        for name, meta in header.items():
            if name == "__metadata__":
                continue
            start, end = meta["data_offsets"]
            nbytes = ELEM[meta["dtype"]]
            for d in meta["shape"]:
                nbytes *= d
            assert end - start == nbytes, (name, end - start, nbytes)
            yield name, meta["dtype"], meta["shape"], path, data_base + start, nbytes


def main():
    stock, tuned, out = sys.argv[1:4]
    if os.path.exists(out):
        sys.exit(f"refusing to overwrite existing {out}")

    tuned_path = os.path.join(tuned, "model.safetensors")
    header, data_base = read_header(tuned_path)
    tower = [t for t in tensors(stock) if t[0].startswith("vision_tower.")]
    if not tower:
        sys.exit("stock checkpoint has no vision_tower.* tensors")
    clash = [t[0] for t in tower if t[0] in header]
    if clash:
        sys.exit(f"tuned checkpoint already has {clash[:3]}")

    # The tuned data blob keeps its offsets; the tower is appended after it.
    tuned_bytes = os.path.getsize(tuned_path) - data_base
    new_header = {k: v for k, v in header.items() if k != "__metadata__"}
    offset = tuned_bytes
    for name, dtype, shape, _, _, nbytes in tower:
        new_header[name] = {"dtype": dtype, "shape": shape,
                            "data_offsets": [offset, offset + nbytes]}
        offset += nbytes
    if "__metadata__" in header:
        new_header["__metadata__"] = header["__metadata__"]
    raw = json.dumps(new_header).encode()
    raw += b" " * ((8 - len(raw) % 8) % 8)

    os.makedirs(out)
    for fn in os.listdir(tuned):
        src = os.path.join(tuned, fn)
        if not fn.endswith(".safetensors") and not fn.startswith(".") and os.path.isfile(src):
            shutil.copy2(src, os.path.join(out, fn))

    with open(os.path.join(out, "model.safetensors"), "wb") as fout:
        fout.write(struct.pack("<Q", len(raw)))
        fout.write(raw)
        with open(tuned_path, "rb") as fin:
            fin.seek(data_base)
            shutil.copyfileobj(fin, fout)
        for _, _, _, path, start, nbytes in tower:
            with open(path, "rb") as fs:
                fs.seek(start)
                remaining = nbytes
                while remaining:
                    chunk = fs.read(min(1 << 24, remaining))
                    fout.write(chunk)
                    remaining -= len(chunk)

    added = sum(t[5] for t in tower)
    print(f"wrote {out}: {len(tower)} tower tensors, {added/2**20:.1f} MiB added, "
          f"file {os.path.getsize(os.path.join(out, 'model.safetensors'))/2**30:.2f} GiB")


if __name__ == "__main__":
    main()
