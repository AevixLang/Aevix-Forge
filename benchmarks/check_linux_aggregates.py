#!/usr/bin/env python3
"""Verify representative Linux aggregates with the release LLVM backend and fixed oracles."""

import argparse
from pathlib import Path
import platform
import shutil
import tempfile

from check_linux_tsv import ROOT, invoke, verify_elf

EARLY = b"before\n"
ALLOCATION_ERROR = b"invalid array length or allocation too large\n"
ARRAY = b"before\n106 6\n53 106\n12 12\n"
SLICE = b"before\n4 0 0\n4 7 11 0\n"


def ok(stdout, *args):
    return args, (0, stdout, b"")


def out_of_bounds(before, index, length, *args):
    diag = f"array index {index} out of bounds (size {length})\n".encode()
    return args, (1, before + diag, b"")


CASES = {
    "flat_i64_structs": [ok(b"10\n20\n10 3 5\n")],
    "flat_struct_bool": [ok(b"true 3 false 7\nfalse 7 true 3\ntrue false 7 3\n")],
    "flat_struct_copy": [ok(b"7 3\n3 7 7 7\n3 7\n")],
    "flat_struct_narrow": [ok(b"-1 4294967295 20\n-2 0 -2\n")],
    "import_slice_borrow": [ok(b"41 41 41\n0 41 0\n47\n-7 4294967295 -7 4294967295\n")],
    "linux_borrowed_slice_bounds": [
        ok(b"before\n44 39\n", "0"),
        out_of_bounds(EARLY, 2, 2, "1"),
        out_of_bounds(EARLY, -1, 2, "2"),
    ],
    "linux_private_i64_refs": [ok(b"44 19 25\n")],
    "defer_cleanup": [ok(b"0\n1\n9\n1\n2\n3\n1\n0\n0\n11\n12\n11\n10\n9\n")],
    "linux_defer_borrowed_text": [
        ok(b"body\nouter/inner\n8\n3\n")
    ],
    "default_int_alias": [ok(b"-2147483648 -2147483647\n")],
    "inferred_i32_gcd": [
        ok(b"6\n", "54", "24"),
        ok(b"6\n", "-54", "-24"),
        ok(b"11\n", "0", "11"),
        ok(b"11\n", "11", "0"),
        ok(b"0\n", "0", "0"),
        ok(b"1\n", "2147483647", "2147483646"),
    ],
    "reachable_private": [ok(b"40\n42\n")],
    "linux_persistent_refs": [ok(b"64 12 52\n")],
    "private_record_returns": [ok(b"7\ntrue -7 35\n2\ntrue -7 10\n3 0\n")],
    "contextual_i32_arithmetic": [ok(b"-4 5 -2147483648 1073741823 -2147483648\n")],
    "private_bool_results": [ok(b"9\ntrue false false\nshort\n")],
    "narrow_slices": [ok(b"2 2 -1 4294967295\n-2 0 -2\n")],
    "linux_local_narrow_slices": [
        ok(b"before\n2 0 0\n-2147483648 4294967295 7 -2\n", "0"),
        (("1",), (1, EARLY, ALLOCATION_ERROR)),
        (("2",), (1, EARLY, ALLOCATION_ERROR)),
        out_of_bounds(b"before\n2 0 0\n", 2, 2, "3"),
        out_of_bounds(b"before\n2 0 0\n", -1, 2, "4"),
    ],
    "linux_local_i64_slices": [
        ok(SLICE, "0"),
        *[((mode,), (1, EARLY, ALLOCATION_ERROR)) for mode in ("1", "2", "3")],
        out_of_bounds(b"before\n4 0 0\n", 4, 4, "4"),
        out_of_bounds(b"before\n4 0 0\n", -1, 4, "5"),
    ],
}


def check(forge, reference, work):
    tools = reference / "libexec/aevix"
    for fixture, cases in CASES.items():
        project = work / fixture
        project.mkdir()
        source = project / "main.aev"
        sample = ROOT / "examples" / fixture
        if sample.is_dir():
            for module in sorted(sample.glob("*.aev")):
                shutil.copyfile(module, project / module.name)
        else:
            shutil.copyfile(sample.with_suffix(".aev"), source)
        (project / "aevix.toml").write_text(
            'name = "aggregate-check"\nversion = "0.1.0"\nentry = "main.aev"\n',
            encoding="ascii",
        )
        builds = {
            "forge": [forge, "-target", "linux-x86_64", "-program", "-frontend",
                      tools / "aevix-frontend", "-sema", tools / "aevix-sema",
                      "-o", project / "forge", source],
            "llvm": [reference / "bin/aevix", "build", "--mode", "release",
                     "-o", project / "llvm"],
        }
        for backend, cmd in builds.items():
            built = invoke(cmd, project)
            if built.returncode:
                raise RuntimeError(f"{backend}/{fixture}: {built.stdout!r} {built.stderr!r}")
            binary = project / backend
            verify_elf(binary)
            for args, expected in cases:
                result = invoke([binary, *args], project)
                actual = (result.returncode, result.stdout, result.stderr)
                if actual != expected:
                    raise RuntimeError(f"{backend}/{fixture}{args}: {actual!r} != {expected!r}")
        print(f"{fixture}: {len(cases)} cases match Forge, LLVM and the expected result")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--forge", type=Path, required=True)
    parser.add_argument("--reference", type=Path, required=True)
    args = parser.parse_args()
    if platform.system() != "Linux" or platform.machine() != "x86_64":
        parser.error("this correctness check runs on Linux x86-64")
    with tempfile.TemporaryDirectory(prefix="forge-linux-aggregates-") as root:
        check(args.forge.resolve(), args.reference.resolve(), Path(root))


if __name__ == "__main__":
    main()
