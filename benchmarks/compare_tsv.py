#!/usr/bin/env python3
"""Compare Forge and Aevix/LLVM release on one deterministic TSV workload."""
import argparse
import json
import os
from pathlib import Path
import platform
import resource
import shutil
import statistics
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]


def invoke(argv, cwd):
    before = resource.getrusage(resource.RUSAGE_CHILDREN)
    start = time.perf_counter_ns()
    run = subprocess.run(argv, cwd=cwd, capture_output=True, timeout=90,
                         env={**os.environ, "AEVIX_OBJECT_CACHE": "0"})
    wall = (time.perf_counter_ns() - start) / 1e6
    after = resource.getrusage(resource.RUSAGE_CHILDREN)
    cpu = 1000 * (after.ru_utime + after.ru_stime - before.ru_utime - before.ru_stime)
    if run.returncode:
        raise RuntimeError(f"{argv}: {run.returncode}\n{run.stderr.decode(errors='replace')}")
    return run, {"wall_ms": round(wall, 6), "cpu_ms": round(cpu, 6)}


def measure(args, work):
    names = ("main.aev", "aevix.toml", "row.aev") if args.example == "tsv_modules" else ("main.aev", "aevix.toml")
    for name in names:
        shutil.copyfile(ROOT / "examples" / args.example / name, work / name)
    data = work / "inputs.tsv"
    total = 0
    with data.open("x", encoding="ascii", newline="") as stream:
        for i in range(args.rows):
            amount = (i * 73 + 389) % 1000001
            quantity = (i * 31 + 7) % 101
            total += amount * quantity
            stream.write(f"{amount}\t{quantity}\n")
    expected = f"{args.rows} {total}\n".encode()
    forge_cli = work / "forge-aevix"
    invoke(["go", "build", "-o", forge_cli, "./cmd/forge-aevix"], ROOT)
    cli = args.reference / "aevix"
    tools = args.reference / "backend/build"
    bins = {name: work / name for name in ("forge-bin", "llvm-bin")}
    builds = {
        "forge-bin": [forge_cli, "-program", "-frontend", tools / "aevix-frontend",
                      "-sema", tools / "aevix-sema", "-o", bins["forge-bin"], work / "main.aev"],
        "llvm-bin": [cli, "build", "--mode", "release", "-o", bins["llvm-bin"]],
    }

    def execute(name):
        run, sample = invoke([bins[name], data], work)
        if run.stdout != expected or run.stderr:
            raise RuntimeError(f"{name}: expected {expected!r}, got {run.stdout!r} {run.stderr!r}")
        return sample

    names = list(builds)
    samples = {name: {"build": [], "run": []} for name in names}
    for name in names:
        invoke(builds[name], work)
        execute(name)
    for i in range(args.repeats):
        for name in (names if i % 2 == 0 else names[::-1]):
            _, sample = invoke(builds[name], work)
            samples[name]["build"].append(sample)
    for i in range(args.repeats):
        for name in (names if i % 2 == 0 else names[::-1]):
            samples[name]["run"].append(execute(name))
    for stages in samples.values():
        for stage, rounds in list(stages.items()):
            stages[stage] = {
                "median_wall_ms": statistics.median(r["wall_ms"] for r in rounds),
                "median_cpu_ms": statistics.median(r["cpu_ms"] for r in rounds),
                "samples": rounds,
            }
    refs = {name: invoke(["git", "-C", repo, "rev-parse", "HEAD"], work)[0].stdout.decode().strip()
            for name, repo in (("forge", ROOT), ("aevix", args.reference))}
    return {
        "example": args.example, "rows": args.rows, "bytes": data.stat().st_size, "output": expected.decode().strip(),
        "platform": platform.platform(), "arch": platform.machine(), "refs": refs,
        "cpu": invoke(["/usr/sbin/sysctl", "-n", "machdep.cpu.brand_string"], work)[0].stdout.decode().strip(),
        "apple_clang": invoke(["xcrun", "clang", "--version"], work)[0].stdout.decode().splitlines()[0],
        "llvm_mode": "release", "aevix_object_cache": False, "repeats": args.repeats,
        "samples": samples,
        "limits": "Warm filesystem; tool processes include startup, frontend, codegen and link. "
                  "Forge Go bootstrap and dataset generation excluded. One workload, not general parity.",
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--reference", type=Path, required=True)
    parser.add_argument("--example", choices=("tsv_summary", "tsv_modules"), default="tsv_summary")
    parser.add_argument("--rows", type=int, default=1_000_000)
    parser.add_argument("--repeats", type=int, default=9)
    parser.add_argument("--temp-root", type=Path)
    args = parser.parse_args()
    args.reference = args.reference.resolve()
    if not 1 <= args.rows <= 1_000_000 or not 3 <= args.repeats <= 99:
        parser.error("require 1 to 1,000,000 rows and 3 to 99 repeats")
    with tempfile.TemporaryDirectory(prefix="forge-tsv-", dir=args.temp_root) as tmp:
        print(json.dumps(measure(args, Path(tmp)), indent=2))


if __name__ == "__main__":
    main()
