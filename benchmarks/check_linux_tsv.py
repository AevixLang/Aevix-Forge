#!/usr/bin/env python3
"""Check the same modular Aevix source under Linux Forge and release LLVM."""

import argparse
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
INVALID = b"tsv-summary: invalid row or row limit exceeded\n"
CANNOT_READ = b"tsv-summary: cannot read input\n"


def invoke(argv, work):
    return subprocess.run(argv, cwd=work, capture_output=True, timeout=120,
                          env={**os.environ, "AEVIX_OBJECT_CACHE": "0"})


def verify_elf(path):
    with path.open("rb") as stream:
        header = stream.read(20)
    if header[:6] != b"\x7fELF\x02\x01" or int.from_bytes(header[18:20], "little") != 62:
        raise RuntimeError(f"{path.name}: expected little-endian, 64-bit x86 ELF")


def check(forge, reference, rows, work):
    src = ROOT / "examples/tsv_modules"
    for name in ("main.aev", "row.aev", "aevix.toml"):
        shutil.copyfile(src / name, work / name)
    tools = reference / "libexec/aevix"
    outputs = {"forge": work / "forge-bin", "llvm": work / "llvm-bin"}
    builds = {
        "forge": [forge, "-target", "linux-x86_64", "-program", "-frontend", tools / "aevix-frontend",
                  "-sema", tools / "aevix-sema", "-o", outputs["forge"], work / "main.aev"],
        "llvm": [reference / "bin/aevix", "build", "--mode", "release", "-o", outputs["llvm"]],
    }
    for label, argv in builds.items():
        result = invoke(argv, work)
        if result.returncode:
            raise RuntimeError(f"{label} build failed: {result.stderr!r}")
        verify_elf(outputs[label])

    normal = "large input.tsv"
    total = 0
    with (work / normal).open("w", encoding="ascii", newline="") as stream:
        for i in range(rows):
            amount = (i * 73 + 389) % 1000001
            quantity = (i * 31 + 7) % 101
            total += amount * quantity
            stream.write(f"{amount}\t{quantity}\n")
    expected = f"{rows} {total}\n".encode()

    def fixture(name, text):
        (work / name).write_bytes(text)
        return name

    cases = [
        ("large", (normal,), (0, expected, b"")),
        ("crlf/no-last-newline", (fixture("crlf.tsv", b"2\t3\r\n4\t5"),), (0, b"2 26\n", b"")),
        ("empty", (fixture("empty.tsv", b""),), (0, b"0 0\n", b"")),
        ("malformed", (fixture("bad.tsv", b"2\t3\n?\t0\n"),), (2, b"", INVALID)),
        ("overlong", (fixture("overlong.tsv", b"1\t" + b"0" * 64 + b"\n"),), (2, b"", CANNOT_READ)),
        ("missing", ("missing.tsv",), (2, b"", b"tsv-summary: cannot open input\n")),
        ("usage", (), (2, b"", b"usage: tsv-summary INPUT.tsv [OUTPUT.json]\n")),
    ]
    if rows == 1000000:
        over = work / "row limit.tsv"
        shutil.copyfile(work / normal, over)
        with over.open("ab") as stream:
            stream.write(b"0\t0\n")
        cases.append(("row-limit", (over.name,), (2, b"", INVALID)))

    for name, args, wanted in cases:
        for backend, binary in outputs.items():
            r = invoke([binary, *args], work)
            if (r.returncode, r.stdout, r.stderr) != wanted:
                raise RuntimeError(f"{backend}/{name}: {(r.returncode, r.stdout, r.stderr)!r} != {wanted!r}")
    for backend, binary in outputs.items():
        report = work / (backend + " отчёт.json")
        sentinel = b"old report\n"
        report.write_bytes(sentinel)
        invalid_inputs = ["bad.tsv"]
        if rows == 1000000:
            invalid_inputs.append(over.name)
        for invalid_input in invalid_inputs:
            r = invoke([binary, invalid_input, report], work)
            if (r.returncode, r.stdout, r.stderr, report.read_bytes()) != (2, b"", INVALID, sentinel):
                raise RuntimeError(f"{backend}/{invalid_input}: failed to preserve existing report")
        r = invoke([binary, normal, report], work)
        wanted_report = f'{{"rows":{rows},"total_cents":{total}}}\n'.encode()
        if (r.returncode, r.stdout, r.stderr, report.read_bytes()) != (0, b"", b"", wanted_report):
            raise RuntimeError(f"{backend}: wrong JSON report")
        blocked = work / (backend + " blocked output")
        blocked.mkdir()
        (blocked / "keep").write_bytes(sentinel)
        r = invoke([binary, normal, blocked], work)
        cannot_replace = b"tsv-summary: cannot replace report\n"
        if (r.returncode, r.stdout, r.stderr) != (2, b"", cannot_replace):
            raise RuntimeError(f"{backend}: expected output replacement failure")
        if (blocked / "keep").read_bytes() != sentinel or list(work.glob(".aevix-output.*")):
            raise RuntimeError(f"{backend}: output failure left a changed directory or temporary file")

    return {"rows": rows, "summary": expected.decode().strip(),
            "cases": [case[0] for case in cases], "backends": list(outputs), "atomic_json_reports": True}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--forge", type=Path, required=True, help="built Linux forge-aevix")
    parser.add_argument("--reference", type=Path, required=True, help="unpacked Linux Aevix bundle")
    parser.add_argument("--rows", type=int, default=1000000)
    args = parser.parse_args()
    if platform.system() != "Linux" or platform.machine() != "x86_64":
        parser.error("this correctness check runs on Linux x86-64")
    if not 1 <= args.rows <= 1000000:
        parser.error("--rows must be 1..1000000")
    with tempfile.TemporaryDirectory(prefix="forge-linux-tsv-") as root:
        print(json.dumps(check(args.forge.resolve(), args.reference.resolve(),
                               args.rows, Path(root)), indent=2))


if __name__ == "__main__":
    main()
