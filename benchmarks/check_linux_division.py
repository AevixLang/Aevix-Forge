#!/usr/bin/env python3
"""Compare checked integer division on Linux x86-64 against Aevix/LLVM."""
import argparse
import json
from pathlib import Path
import platform
import shutil
import sys
import tempfile

sys.dont_write_bytecode = True
from check_linux_tsv import ROOT, invoke, verify_elf

NORMAL = (
    b"before\n-3 -2 -429496729 -3\n1844674407370955161 -2\n252645135 0 true\n"
)
ZERO = b"integer division or remainder by zero\n"
OVERFLOW = b"signed integer division or remainder overflow\n"
EXPECTED = {
    "0": (0, NORMAL, b""),
    **{str(i): (1, b"before\n", OVERFLOW) for i in (1, 2, 7, 8, 9)},
    **{str(i): (1, b"before\n", ZERO) for i in (3, 4, 5, 6)},
}


def check(forge, reference, work):
    shutil.copyfile(ROOT / "examples/linux_checked_division.aev", work / "main.aev")
    (work / "aevix.toml").write_text(
        'name = "division-check"\nversion = "0.1.0"\nentry = "main.aev"\n',
        encoding="utf-8",
    )
    tools = reference / "libexec/aevix"
    outputs = {"forge": work / "forge-bin", "llvm": work / "llvm-bin"}
    builds = {
        "forge": [forge, "-target", "linux-x86_64", "-program", "-frontend", tools / "aevix-frontend",
                  "-sema", tools / "aevix-sema", "-o", outputs["forge"], work / "main.aev"],
        "llvm": [reference / "bin/aevix", "build", "--mode", "release", "-o", outputs["llvm"]],
    }
    for name, command in builds.items():
        build = invoke(command, work)
        if build.returncode:
            raise RuntimeError(f"{name} build failed: {build.stderr!r}")
        verify_elf(outputs[name])
        for mode, expected in EXPECTED.items():
            run = invoke([outputs[name], mode], work)
            actual = (run.returncode, run.stdout, run.stderr)
            if actual != expected:
                raise RuntimeError(f"{name}, mode {mode}: {actual!r} != {expected!r}")
    return {"modes": len(EXPECTED), "backends": list(outputs)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--forge", type=Path, required=True, help="built Linux forge-aevix")
    parser.add_argument("--reference", type=Path, required=True, help="unpacked Linux Aevix bundle")
    args = parser.parse_args()
    if platform.system() != "Linux" or platform.machine() != "x86_64":
        parser.error("this correctness check runs on Linux x86-64")
    with tempfile.TemporaryDirectory(prefix="forge-linux-division-") as root:
        print(json.dumps(check(args.forge.resolve(), args.reference.resolve(), Path(root))))


if __name__ == "__main__":
    main()
