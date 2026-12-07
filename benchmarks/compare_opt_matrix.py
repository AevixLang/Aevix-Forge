#!/usr/bin/env python3
"""Measure the 2-by-2 Forge register optimization matrix on TSV summary."""
import argparse
import hashlib
import json
from pathlib import Path
import platform
import random
import statistics
import subprocess
import sys
import tempfile

sys.dont_write_bytecode = True
from compare_tsv import ROOT, invoke

PROFILES = {
    "neither": "cell-regs,word-temps",
    "cells": "word-temps",
    "temps": "cell-regs",
    "both": "",
}


def measure(args, work):
    data = work / "input.tsv"
    total = 0
    with data.open("x", encoding="ascii", newline="") as stream:
        for i in range(args.rows):
            amount = (i * 73 + 389) % 1000001
            quantity = (i * 31 + 7) % 101
            total += amount * quantity
            stream.write(f"{amount}\t{quantity}\n")
    expected = f"{args.rows} {total}\n".encode()
    malformed = work / "bad.tsv"
    malformed.write_bytes(b"17\t2\n99\tx\n")
    overlong = work / "long.tsv"
    overlong.write_bytes(b"17\t2\n" + b"0" * 65)
    empty = work / "empty.tsv"
    empty.touch()
    cases = (
        ([malformed], 2, b"", b"tsv-summary: invalid row or row limit exceeded\n"),
        ([overlong], 2, b"", b"tsv-summary: cannot read input\n"),
        ([work / "missing.tsv"], 2, b"", b"tsv-summary: cannot open input\n"),
        ([empty], 0, b"0 0\n", b""),
        ([], 2, b"", b"usage: tsv-summary INPUT.tsv\n"),
    )
    driver = work / "forge-aevix"
    invoke(["go", "build", "-o", driver, "./cmd/forge-aevix"], ROOT)
    tool_dir = args.reference / "backend/build"
    src = ROOT / "examples/tsv_summary/main.aev"
    builds, assembly = {}, {}
    samples = {name: {"build": [], "run": []} for name in PROFILES}

    def execute(name):
        run, sample = invoke([work / name, data], work)
        if run.stdout != expected or run.stderr:
            raise RuntimeError(f"{name}: mismatched output {run.stdout!r} {run.stderr!r}")
        return sample

    for name, disabled in PROFILES.items():
        cmd = [driver, "-program", "-frontend", tool_dir / "aevix-frontend",
               "-sema", tool_dir / "aevix-sema", "-no-opt=" + disabled]
        assembly[name] = hashlib.sha256(invoke([*cmd, src], work)[0].stdout).hexdigest()
        builds[name] = [*cmd, "-o", work / name, src]
        invoke(builds[name], work)
        execute(name)
        for argv, status, stdout, stderr in cases:
            result = subprocess.run([work / name, *argv], capture_output=True, timeout=15, cwd=work)
            if (result.returncode, result.stdout, result.stderr) != (status, stdout, stderr):
                raise RuntimeError(f"{name} {argv}: changed behavior: {result!r}")

    rng = random.Random(6031)
    for phase in ("build", "run"):
        for _ in range(args.repeats):
            order = list(PROFILES)
            rng.shuffle(order)
            for name in order:
                sample = invoke(builds[name], work)[1] if phase == "build" else execute(name)
                samples[name][phase].append(sample)

    contrasts = {}
    for phase in ("build", "run"):
        contrasts[phase] = {}
        for metric in ("wall_ms", "cpu_ms"):
            n, c, t, b = ([r[metric] for r in samples[name][phase]] for name in PROFILES)
            contrasts[phase][metric] = {
                "cells_when_alone": statistics.median(y - x for x, y in zip(n, c)),
                "temps_when_alone": statistics.median(y - x for x, y in zip(n, t)),
                "interaction": statistics.median(w - y - z + x for x, y, z, w in zip(n, c, t, b)),
            }

    refs = {name: invoke(["git", "-C", repo, "rev-parse", "HEAD"], work)[0].stdout.decode().strip()
            for name, repo in (("forge", ROOT), ("aevix", args.reference))}
    return {
        "platform": platform.platform(), "arch": platform.machine(), "refs": refs,
        "cpu": invoke(["/usr/sbin/sysctl", "-n", "machdep.cpu.brand_string"], work)[0].stdout.decode().strip(),
        "rows": args.rows, "repeats": args.repeats, "output": expected.decode().strip(),
        "disabled": PROFILES, "assembly_sha256": assembly,
        "median_ms": {name: {phase: {k: statistics.median(r[k] for r in rounds)
                                    for k in ("wall_ms", "cpu_ms")}
                             for phase, rounds in stages.items()}
                      for name, stages in samples.items()},
        "paired_delta_ms": contrasts, "samples": samples,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--reference", type=Path, required=True)
    parser.add_argument("--rows", type=int, default=1_000_000)
    parser.add_argument("--repeats", type=int, default=11)
    parser.add_argument("--temp-root", type=Path)
    args = parser.parse_args()
    args.reference = args.reference.resolve()
    if not 1 <= args.rows <= 1_000_000 or not 3 <= args.repeats <= 99:
        parser.error("require 1 to 1,000,000 rows and 3 to 99 repeats")
    with tempfile.TemporaryDirectory(prefix="forge-matrix-", dir=args.temp_root) as tmp:
        print(json.dumps(measure(args, Path(tmp)), indent=2))


if __name__ == "__main__":
    main()
