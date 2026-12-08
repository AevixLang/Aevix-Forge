import argparse
import hashlib
import json
import os
from pathlib import Path
import random
import resource
import statistics
import subprocess
import tempfile
import time

parser = argparse.ArgumentParser()
for name in ("driver", "reference", "source", "out"):
    parser.add_argument("--"+name, type=Path, required=True)
parser.add_argument("--forge-sha", required=True)
parser.add_argument("--llvm-sha", required=True)
parser.add_argument("--seed", type=int, required=True)
parser.add_argument("--rounds", default=11, type=int)
parser.add_argument("--program", choices=("ledger","report","join"), default="ledger")
parser.add_argument("--matrix", choices=("registers","byte-equality","byte-match","default"), default="registers")
parser.add_argument("--rows", default=100000, type=int)
a = parser.parse_args()
if a.rounds < 1 or a.rows < 161:
    parser.error("require at least one measured round and 161 rows")
rng = random.Random(a.seed)
source = a.source.resolve()
ref = a.reference.resolve()
driver = a.driver.resolve()
tools = ref / "backend" / "build"
env = {**os.environ, "AEVIX_OBJECT_CACHE":"0"}
matrix = {
    "none": "cell-regs,word-temps",
    "cells": "word-temps",
    "temps": "cell-regs",
    "both": "",
    "llvm": "",
}
if a.matrix == "byte-equality":
    matrix = {
        "none": "cell-regs,word-temps,byte-equality",
        "registers": "byte-equality",
        "bytes": "cell-regs,word-temps",
        "both": "",
        "llvm": "",
    }
elif a.matrix == "byte-match":
    matrix = {
        "neither": "byte-equality,byte-match",
        "compare": "byte-match",
        "ordinal": "byte-equality",
        "both": "",
        "llvm": "",
    }
if a.matrix == "default":
    matrix = {"forge": "", "llvm": ""}
keys = [f"cat-{(i*13+19)%161:03d}" for i in range(161)]
totals = dict.fromkeys(keys, 0)
counts = dict.fromkeys(keys, 0)
rows = []
for i in range(a.rows):
    key, amount = keys[i % len(keys)], (i*7)%41-20
    rows.append(f"{key}\t{amount}\n".encode())
    totals[key] += amount
    counts[key] += 1
data = b"".join(rows)
expected = b"".join(f"{key}\t{amount}\n".encode() for key, amount in totals.items())
if a.program == "report":
    groups = [{"category": key, "count": counts[key], "total_cents": totals[key]} for key in keys]
    expected = (json.dumps({"rows": a.rows, "groups": groups}, separators=(",", ":")) + "\n").encode()
if a.program == "join":
    lookup = {f"K{i:04d}": f"name-{i}-雪" for i in range(2048)}
    pairs = [(f"K{(i*67+11)%2048:04d}", f"order-{i}") for i in range(a.rows)]
    data = "".join(f"{key}\t{value}\n" for key,value in pairs).encode()
    table = "".join(f"{key}\t{value}\n" for key,value in lookup.items()).encode()
    expected = "".join(f"{key}\t{value}\t{lookup[key]}\n" for key,value in pairs).encode()
result = {name: {"build": [], "run": []} for name in matrix}

def run(command, cwd):
    t = time.perf_counter_ns()
    r0 = resource.getrusage(resource.RUSAGE_CHILDREN)
    p = subprocess.run(command, cwd=cwd, env=env, capture_output=True, timeout=60)
    r1 = resource.getrusage(resource.RUSAGE_CHILDREN)
    return p, ((time.perf_counter_ns()-t)/1e6,
               ((r1.ru_utime+r1.ru_stime)-(r0.ru_utime+r0.ru_stime))*1000)

def order():
    names = list(matrix)
    rng.shuffle(names)
    return names

with tempfile.TemporaryDirectory(prefix=f"forge-{a.program}-matrix-") as directory:
    work = Path(directory)
    source_data = work / "journal.tsv"
    source_data.write_bytes(data)
    config = work / "config.json"
    config.write_text('{"max_groups":512}\n')
    lookup_file, joined = work / "lookup.tsv", work / "joined.tsv"
    if a.program == "join":
        lookup_file.write_bytes(table)
    binaries = {name: work/name for name in matrix}
    def invoke(phase, name):
        exe = binaries[name]
        if phase == "build":
            argv = [ref/"aevix", "build", "--mode", "release", "-o", exe] if name == "llvm" else [
                driver, "-program", "-frontend", tools/"aevix-frontend", "-sema", tools/"aevix-sema", "-stdlib",
                ref/"stdlib", "-workspace", source.parent, "-no-opt="+matrix[name], "-o", exe, source/"main.aev"]
            p, timing = run(argv, source)
            if p.returncode or not exe.is_file():
                raise RuntimeError((name,p.returncode,p.stdout,p.stderr))
        else:
            if a.program == "join":
                joined.unlink(missing_ok=True)
                p, timing = run([exe, lookup_file, source_data, joined], work)
                if (p.returncode, p.stdout, p.stderr) != (0,b"",b"") or joined.read_bytes()!=expected:
                    raise RuntimeError((name,p.returncode,p.stdout[:150],p.stderr))
            else:
                argv = [exe, config, source_data] if a.program == "report" else [exe, source_data]
                p, timing = run(argv, work)
                if (p.returncode, p.stdout, p.stderr) != (0,expected,b""):
                    raise RuntimeError((name,p.returncode,p.stdout[:150],p.stderr))
        return timing
    for phase in ("build","run"):
        for iteration in range(a.rounds+1):
            for name in order():
                time_point = invoke(phase,name)
                if iteration:
                    result[name][phase].append(time_point)
    sizes={name: exe.stat().st_size for name,exe in binaries.items()}

data_result = {
    "forge": a.forge_sha, "llvm": a.llvm_sha, "seed": a.seed,
    "rounds": a.rounds, "rows": a.rows, "input_bytes": len(data),
    "expected_sha256": hashlib.sha256(expected).hexdigest(),
    "executables": sizes, "program": a.program, "matrix": matrix, "metrics": {},
}
for name, phases in result.items():
    data_result["metrics"][name] = {}
    for phase, values in phases.items():
        llvm = result["llvm"][phase]
        med = statistics.median
        metric = {"wall_ms": med(v[0] for v in values), "cpu_ms": med(v[1] for v in values),
                  "paired_wall_vs_llvm": med(v[0]/l[0] for v,l in zip(values,llvm)),
                  "paired_cpu_vs_llvm": med(v[1]/l[1] for v,l in zip(values,llvm)),
                  "samples":values}
        data_result["metrics"][name][phase] = metric
        print(f"{name} {phase}: {metric['wall_ms']:.3f} ms wall, {metric['cpu_ms']:.3f} ms cpu",flush=True)
a.out.write_text(json.dumps(data_result,indent=2)+"\n")
