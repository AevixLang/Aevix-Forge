#!/usr/bin/env python3
"""Measure three division strategies with four register profiles on real ARM64."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import random
import resource
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

sys.dont_write_bytecode = True
from compare_scalar import ROOT, invoke

REGISTERS = {
    "neither": ("cell-regs", "word-temps"),
    "cells": ("word-temps",),
    "temps": ("cell-regs",),
    "both": (),
}
DIVISION = {
    "divide": ("reciprocal-i64",),
    "local": ("hoist-reciprocal-i64",),
    "hoisted": (),
}
PROFILES = {f"{division}/{regs}": [*disabled, *reg_disabled]
            for division, disabled in DIVISION.items()
            for regs, reg_disabled in REGISTERS.items()}


def run_sample(binary, work, expected):
    before = resource.getrusage(resource.RUSAGE_CHILDREN)
    start = time.perf_counter_ns()
    run = subprocess.run([binary], cwd=work, capture_output=True, timeout=90)
    wall_ns = time.perf_counter_ns() - start
    after = resource.getrusage(resource.RUSAGE_CHILDREN)
    if run.returncode or run.stderr or run.stdout != expected:
        raise RuntimeError(f"{binary.name}: {run.returncode}, {run.stdout!r}, {run.stderr!r}")
    return {"wall_ms": wall_ns / 1e6,
            "cpu_ms": 1000 * (after.ru_utime + after.ru_stime - before.ru_utime - before.ru_stime)}


def measure(args, work):
    driver = work / "forge-aevix"
    invoke(["go", "build", "-o", driver, "./cmd/forge-aevix"], ROOT)
    tool_dir = args.reference / "backend/build"
    aevix = args.reference / "aevix"
    source = ROOT / "benchmarks/reciprocal_recurrence.aev"
    llvm = work / "llvm-src"
    llvm.mkdir()
    shutil.copyfile(source, llvm / "main.aev")
    (llvm / "aevix.toml").write_text(
        'name = "scalar-recurrence"\nversion = "0.1.0"\nentry = "main.aev"\n', encoding="utf-8")
    oracle = 1
    for _ in range(5_000_000):
        oracle = (oracle * 17 + 23) % 1000000007
    expected = f"{oracle}\n".encode()

    commands, paths, assembly = {}, {}, {}
    for name, disabled in PROFILES.items():
        binary = work / name.replace("/", "-")
        command = [driver, "-program", "-frontend", tool_dir / "aevix-frontend",
                   "-sema", tool_dir / "aevix-sema", "-no-opt=" + ",".join(disabled)]
        asm = invoke([*command, source], work)[0]
        if (b"\tsmulh " in asm) != (not name.startswith("divide/")):
            raise RuntimeError(f"{name}: reciprocal switch did not change assembly as expected")
        assembly[name] = hashlib.sha256(asm).hexdigest()
        paths[name] = binary
        commands[name] = ([*command, "-o", binary, source], work)
    paths.update({"llvm": work / "llvm", "c": work / "c"})
    commands.update({
        "llvm": ([aevix, "build", "--mode", "release", "-o", paths["llvm"]], llvm),
        "c": ([args.cc, "-O2", "-o", paths["c"], ROOT / "benchmarks/scalar_recurrence.c"], work),
    })
    for name, (command, cwd) in commands.items():
        invoke(command, cwd)
        run_sample(paths[name], work, expected)

    names = list(commands)
    phases = {"build": {name: [] for name in names}, "run": {name: [] for name in names}}
    sizes = {name: paths[name].stat().st_size for name in names}
    rng = random.Random(args.seed)
    for phase in phases:
        for _ in range(args.repeats):
            order = names.copy()
            rng.shuffle(order)
            for name in order:
                if phase == "run":
                    sample = run_sample(paths[name], work, expected)
                else:
                    _, wall, cpu = invoke(*commands[name])
                    sample = {"wall_ms": wall, "cpu_ms": cpu}
                phases[phase][name].append(sample)

    for name in names:
        run_sample(paths[name], work, expected)

    paired = {}
    for phase, results in phases.items():
        paired[phase] = {}
        for metric in ("wall_ms", "cpu_ms"):
            samples = {name: [r[metric] for r in results[name]] for name in names}

            def delta(base, choice):
                a, b = samples[base], samples[choice]
                return {"median_delta_ms": statistics.median(y - x for x, y in zip(a, b)),
                        "median_ratio": statistics.median(y / x for x, y in zip(a, b) if x > 0),
                        "wins": sum(y < x for x, y in zip(a, b))}

            interactions = {}
            for div in DIVISION:
                n, c, t, b = (samples[f"{div}/{regs}"] for regs in REGISTERS)
                interactions[div] = statistics.median(w - y - z + x for x, y, z, w in zip(n, c, t, b))
            paired[phase][metric] = {
                "reciprocal_by_registers": {r: delta(f"divide/{r}", f"local/{r}") for r in REGISTERS},
                "hoist_by_registers": {r: delta(f"local/{r}", f"hoisted/{r}") for r in REGISTERS},
                "cells_by_division": {d: delta(f"{d}/neither", f"{d}/cells") for d in DIVISION},
                "temps_by_division": {d: delta(f"{d}/neither", f"{d}/temps") for d in DIVISION},
                "cells_temps_interaction_ms": interactions,
                "default_vs_llvm": delta("llvm", "hoisted/both"),
                "default_vs_c": delta("c", "hoisted/both"),
            }

    def info(command):
        return invoke(command, work)[0].decode().strip()

    return {
        "platform": platform.platform(),
        "arch": platform.machine(),
        "cpu": info(["/usr/sbin/sysctl", "-n", "machdep.cpu.brand_string"]),
        "xcode": info(["xcrun", "clang", "--version"]),
        "c_compiler": info([args.cc, "--version"]),
        "c_flags": ["-O2"],
        "go": info(["go", "version"]),
        "aevix": info([aevix, "--version"]),
        "forge_commit": info(["git", "-C", ROOT, "rev-parse", "HEAD"]),
        "forge_changes": info(["git", "-C", ROOT, "status", "--short"]),
        "aevix_commit": info(["git", "-C", args.reference, "rev-parse", "HEAD"]),
        "source_sha256": hashlib.sha256(source.read_bytes()).hexdigest(),
        "source": "benchmarks/reciprocal_recurrence.aev",
        "expected": expected.decode().strip(),
        "seed": args.seed, "repeats": args.repeats, "profiles": PROFILES,
        "assembly_sha256": assembly, "executable_bytes": sizes, "paired": paired,
        "median_ms": {phase: {name: {metric: statistics.median(r[metric] for r in rows)
                                    for metric in ("wall_ms", "cpu_ms")}
                              for name, rows in result.items()}
                      for phase, result in phases.items()},
        "samples": phases,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--reference", type=Path, required=True)
    parser.add_argument("--cc", default="clang")
    parser.add_argument("--repeats", type=int, default=13)
    parser.add_argument("--seed", type=int, default=6071)
    parser.add_argument("--temp-root", type=Path)
    args = parser.parse_args()
    if platform.system() != "Darwin" or platform.machine() != "arm64":
        parser.error("run timings on a physical macOS ARM64 host")
    if not 3 <= args.repeats <= 99:
        parser.error("require 3 to 99 repeats")
    args.reference = args.reference.resolve()
    os.environ["AEVIX_OBJECT_CACHE"] = "0"
    with tempfile.TemporaryDirectory(prefix="forge-reciprocal-matrix-", dir=args.temp_root) as tmp:
        print(json.dumps(measure(args, Path(tmp)), indent=2))


if __name__ == "__main__":
    main()
