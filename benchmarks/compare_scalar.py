#!/usr/bin/env python3
"""Compare matched Aevix/Forge, Aevix/LLVM and optimized C executables."""
import argparse
import json
import os
from pathlib import Path
import platform
import random
import resource
import shutil
import statistics
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
WORKLOADS = ("scalar_recurrence", "gcd_batch", "array_ring", "slice_stride", "epoch_scratch", "borrowed_epoch", "f64_smooth")
# 16 lanes updated 100,000 times apiece. Sum initial values plus
# the arithmetic series of increments, independently of the programs.
ARRAY_RING_ORACLE = 100_000 * sum(range(16)) + 16 * 3 * (100_000 * 100_001 // 2)
# The odd stride visits each of the 32768 lanes exactly once per cycle.
# Every lane contributes 3 + 6 + ... + 192 over 64 cycles.
SLICE_STRIDE_ORACLE = 32_768 * 3 * (64 * 65 // 2)
CHECKSUMS = {"array_ring": ARRAY_RING_ORACLE, "slice_stride": SLICE_STRIDE_ORACLE,
             "epoch_scratch": 250_000 * 250_001 // 2,
             "borrowed_epoch": 600_000 * 600_001 // 2}


def invoke(argv, cwd):
    before = resource.getrusage(resource.RUSAGE_CHILDREN)
    start = time.perf_counter_ns()
    run = subprocess.run(argv, cwd=cwd, capture_output=True, timeout=90)
    wall_ns = time.perf_counter_ns() - start
    after = resource.getrusage(resource.RUSAGE_CHILDREN)
    if run.returncode:
        raise RuntimeError(f"{argv}: {run.returncode}\n{run.stderr.decode(errors='replace')}")
    return run.stdout, round(wall_ns / 1e6, 6), round(1000 * (
        after.ru_utime + after.ru_stime - before.ru_utime - before.ru_stime), 6)

def measure(args, d):
    llvm_src = d / "llvm-src"
    llvm_src.mkdir()
    shutil.copyfile(ROOT / f"benchmarks/{args.workload}.aev", llvm_src / "main.aev")
    (llvm_src / "aevix.toml").write_text(f'[package]\nname = "{args.workload}"\nversion = "0.1.0"\nentry = "main.aev"\n')
    cli = args.reference / "aevix"
    tools = args.reference / "backend/build"
    forge = d / "forge-aevix"
    invoke(["go", "build", "-o", forge, "./cmd/forge-aevix"], ROOT)
    names = ("forge", "llvm", "c")
    c_flags = ["-O2", "-ffp-contract=off"] if args.workload == "f64_smooth" else ["-O2"]
    commands = {
        "forge": ([forge, "-frontend", tools/"aevix-frontend", "-sema", tools/"aevix-sema",
                   "-program", "-o", d/"forge", ROOT/f"benchmarks/{args.workload}.aev"], d),
        "llvm": ([cli, "build", "--mode", "release", "-o", d/"llvm"], llvm_src),
        "c": ([args.cc, *c_flags, "-o", d/"c", ROOT/f"benchmarks/{args.workload}.c"], d),
    }
    builds = {}
    for name in names:
        argv, cwd = commands[name]
        _, wall, cpu = invoke(argv, cwd)
        builds[name] = {"wall_ms":wall, "cpu_ms":cpu, "executable_bytes":(d/name).stat().st_size}
    expected = None
    for name in names:
        out,_,_ = invoke([d/name],d)
        if expected is None:
            expected = out
        if not out or out!=expected:
            raise RuntimeError(f"output mismatch before benchmark: {name} has {out!r}, expected {expected!r}")
    if args.workload in CHECKSUMS and expected != f"{CHECKSUMS[args.workload]}\n".encode():
        raise RuntimeError(f"checksum does not match the independent oracle: {expected!r}")
    if args.workload == "f64_smooth" and expected != b"1.166667 1999998.833333\n":
        raise RuntimeError(f"floating recurrence does not match the analytic oracle: {expected!r}")
    samples = {name:[] for name in names}
    rng = random.Random(6081)
    for _ in range(args.repeats):
        order=list(names)
        rng.shuffle(order)
        for name in order:
            out,wall,cpu = invoke([d/name],d)
            if out!=expected:
                raise RuntimeError(f"inconsistent output: {name} has {out!r}")
            samples[name].append({"wall_ms":wall,"cpu_ms":cpu})
    compiler,_,_=invoke([args.cc,"--version"],d)
    toolvers,_,_=invoke([cli,"--version"],d)
    host,_,_=invoke(["/usr/sbin/sysctl","-n","machdep.cpu.brand_string"],d)
    refs={}
    for key,repo in [("forge",ROOT),("aevix",args.reference)]:
        commit,_,_=invoke(["git","-C",repo,"rev-parse","HEAD"],d)
        refs[key]=commit.decode().strip()
    return {
        "workload":args.workload, "platform":platform.platform(), "arch":platform.machine(),
        "cpu":host.decode().strip(), "refs":refs,
        "c_compiler":compiler.decode().splitlines()[0],
        "c_flags": c_flags,
        "aevix_version":toolvers.decode().strip(),
        "repeats":args.repeats,
        "builds_single_cold_sample":builds,
        "output":expected.decode().strip(),
        "runtime":{name:{"median_wall_ms":statistics.median(s["wall_ms"] for s in trail),
                         "median_cpu_ms":statistics.median(s["cpu_ms"] for s in trail),
                         "samples":trail} for name,trail in samples.items()},
        "limits":"One workload per run; single build sample per tool. No inference of general parity."
    }

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--reference", type=Path, required=True, help="built Aevix reference worktree")
    parser.add_argument("--workload", choices=WORKLOADS, default=WORKLOADS[0])
    parser.add_argument("--cc", default="clang", help="C compiler executable")
    parser.add_argument("--repeats", type=int, default=9)
    parser.add_argument("--temp-root", type=Path, help="optional directory for temporary builds")
    args = parser.parse_args()
    args.reference=args.reference.resolve()
    if not 3<=args.repeats<=100:
        parser.error("--repeats must be between 3 and 100")
    with tempfile.TemporaryDirectory(prefix="forge-baseline-", dir=args.temp_root) as tmp:
        result=measure(args,Path(tmp))
    print(json.dumps(result,indent=2))

if __name__=="__main__":
    main()
