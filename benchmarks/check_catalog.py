"""End-to-end check of the unchanged Aevix Catalog source, no timing."""
import os
from pathlib import Path
import random
import subprocess
import sys
import tempfile

forge, llvm = (str(Path(x).resolve(strict=True)) for x in sys.argv[1:3])
with tempfile.TemporaryDirectory(prefix="forge-catalog-e2e-") as tmp:
    os.chdir(tmp)
    index = Path("index")
    header = b"AEVIX-CATALOG-1\n"
    checks = 0

    def case(name, argv, status, stdout=b"", stderr=None, initial=None, resulting=None):
        global checks
        observations = []
        for exe in (forge, llvm):
            if index.exists():
                index.unlink()
            if initial is not None:
                index.write_bytes(initial)
            done = subprocess.run([exe, *argv], capture_output=True, timeout=30)
            result = index.read_bytes() if index.exists() else None
            observed = done.returncode, done.stdout, done.stderr, result
            observations.append(observed)
            assert done.returncode == status, (name, exe, observed[:3])
            assert done.stdout == stdout, (name, exe, observed[:3])
            if stderr is not None:
                assert done.stderr == stderr, (name, exe, observed[:3])
            assert result == resulting, (name, exe, "unexpected file bytes",
                                        len(result or b""), len(resulting or b""))
            assert not list(Path(".").glob(".aevix-output.*"))
            assert not list(Path(".").glob(".aevix-stage.*"))
        assert observations[0] == observations[1], (name, [x[:3] for x in observations])
        checks += 1
        print("matched", name, flush=True)

    def inputs(name, *contents):
        folder = Path(name)
        folder.mkdir()
        for i, data in enumerate(contents):
            (folder / f"{i}.tsv").write_bytes(data)
        (folder / "ignored.TSV").write_bytes(b"malformed")
        (folder / "ignored-subdirectory").mkdir()

    inputs("mixed", b"b\tlast\r\nA\tfirst", "猫\t雪\nempty\t\n".encode())
    lines = [b"A\tfirst", b"b\tlast", b"empty\t", "猫\t雪".encode()]
    small = header + b"\n".join(lines) + b"\n"
    old = b"previous-file"
    case("mixed import with LF/CRLF and empty value", ["import", "mixed", "index"],
         0, stderr=b"", initial=old, resulting=small)
    case("find Unicode", ["find", "index", "猫"], 0, "雪\n".encode(),
         b"", small, small)
    case("find empty value", ["find", "index", "empty"], 0, b"\n", b"", small, small)
    case("not found", ["find", "index", "absent"], 3, initial=small, resulting=small)
    case("statistics", ["stats", "index"], 0,
         f"records=4\nrecord_bytes={sum(map(len, lines))}\n".encode(), b"", small, small)
    inputs("empty")
    case("empty directory", ["import", "empty", "index"], 0, stderr=b"",
         initial=old, resulting=header)
    inputs("duplicate", b"a\t1\n", b"a\t2\n")
    case("duplicate preserves prior index", ["import", "duplicate", "index"],
         2, initial=old, resulting=old)
    inputs("malformed", b"good\trow\n", b"too\tmany\tfields\n")
    case("malformed preserves prior index", ["import", "malformed", "index"],
         2, initial=old, resulting=old)
    inputs("empty-key", b"\tvalue\n")
    case("empty key", ["import", "empty-key", "index"], 2, initial=old, resulting=old)
    case("missing directory", ["import", "missing", "index"], 2, initial=old, resulting=old)
    case("missing index", ["stats", "index"], 2)
    case("usage", [], 2)
    bad = b"wrong-header\n"
    case("invalid header", ["stats", "index"], 2, initial=bad, resulting=bad)
    bad = header + b"z\tlast\na\tfirst\n"
    case("reject late corruption even on matching search", ["find", "index", "z"],
         2, initial=bad, resulting=bad)
    rows = [f"record-{i:04d}\tvalue{13*i % 113}".encode() for i in range(8192)]
    shuffled = rows[:]
    random.Random(199).shuffle(shuffled)
    groups = [shuffled[i:i+1024] for i in range(0, len(shuffled), 1024)]
    inputs("large", *(b"\n".join(group) + b"\n" for group in groups))
    big = header + b"\n".join(rows) + b"\n"
    case("8192-record import against independent sorted bytes", ["import", "large", "index"],
         0, stderr=b"", resulting=big)
    case("8192-record statistics", ["stats", "index"], 0,
         f"records=8192\nrecord_bytes={sum(map(len, rows))}\n".encode(), b"", big, big)
    (Path("large") / "extra.tsv").write_bytes(b"zzzz\tone-too-many\n")
    case("8193 records preserve prior index", ["import", "large", "index"], 2,
         initial=old, resulting=old)
    print(f"{checks} cases matched")
