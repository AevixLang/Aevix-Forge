from pathlib import Path
import subprocess
import sys
import tempfile

def check(binaries):
    with tempfile.TemporaryDirectory(prefix="forge-ledger-") as root:
        path = Path(root) / "journal.tsv"
        count = 0

        def run(name, args, data=None, expected=b"", error=b"", status=0):
            nonlocal count
            if data is not None:
                path.write_bytes(data)
            for binary in binaries:
                proc = subprocess.run([binary, *args], cwd=root, capture_output=True, timeout=30)
                actual = proc.returncode, proc.stdout, proc.stderr
                want = status, expected, error
                if actual != want:
                    raise RuntimeError(f"{name}, {binary}: got {actual!r}, want {want!r}")
            count += 1
            print(f"matched {name}", flush=True)

        def journal(name, data, expected=b""):
            run(name, [path.name], data, expected)

        def reject(name, data, line, msg):
            run(name, [path.name], data, error=f"ledger: line {line}: {msg}\n".encode(), status=2)

        run("missing command argument", [], error=b"Usage: ledger_stream <file.tsv>\n", status=2)
        run("missing input", ["missing.tsv"], error=b"ledger: cannot open missing.tsv\n", status=2)
        journal("empty", b"")
        journal("repeated categories", b"food\t120\nbooks\t50\nfood\t-20\n", b"food\t100\nbooks\t50\n")
        journal("CRLF, blank row, final line without newline and case sensitivity",
                b"_A-01\t-3\r\n\r\n_a-01\t8\r\n_A-01\t3", b"_A-01\t0\n_a-01\t8\n")
        journal("signed extremes", b"min\t-2147483648\nmax\t2147483647\n", b"min\t-2147483648\nmax\t2147483647\n")
        bad = "expected category TAB signed i32 cents"
        for name, row in (("overflow in amount", b"a\t2147483648"), ("underflow in amount", b"a\t-2147483649"), ("extra field", b"a\t3\t4"), ("plus sign", b"a\t+1")):
            reject(name, b"good\t7\n" + row, 2, bad)
        reject("positive total overflow", b"a\t2147483647\na\t1\n", 2, "total exceeds signed i32 cents")
        reject("negative total overflow", b"a\t-2147483648\na\t-1\n", 2, "total exceeds signed i32 cents")
        reject("invalid category", b"ok\t1\nnot a slug\t2\n", 2, "category must be an ASCII slug")
        reject("49-byte category", b"a"*49 + b"\t2\n", 1, "category size or count limit exceeded")
        reject("overlong physical line", b"a"*4097 + b"\t1\n", 1, "exceeds 4096 bytes")
        data = b"".join(f"GROUP-{i:03d}\t{i}\n".encode() for i in range(512))
        journal("512 categories in first-seen order", data, data)
        reject("513 categories", data + b"another\t1\n", 513, "category size or count limit exceeded")
        keys = [f"cat-{(i * 13 + 19) % 161:03d}" for i in range(161)]
        totals = dict.fromkeys(keys, 0)
        rows = []
        for i in range(8192):
            key, amount = keys[i % len(keys)], (i * 7) % 41 - 20
            rows.append(f"{key}\t{amount}\n".encode())
            totals[key] += amount
        journal("8192 streamed rows with independent totals", b"".join(rows),
                b"".join(f"{key}\t{amount}\n".encode() for key, amount in totals.items()))
        print(f"{count} scenarios matched against independently computed results")

if __name__ == "__main__":
    if len(sys.argv) < 2:
        raise SystemExit("usage: compare.py BIN [BIN ...]")
    check([str(Path(p).resolve(strict=True)) for p in sys.argv[1:]])
