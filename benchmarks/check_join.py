from pathlib import Path
import subprocess
import sys
import tempfile

USAGE = b"Usage: aevix-join [--skip-missing] <lookup.tsv> <input.tsv|-> <output.tsv>\n"
SAVED = b"previous result\n"
PATHS = ("lookup.tsv", "input.tsv", "joined.tsv")

def compare(binaries):
    with tempfile.TemporaryDirectory(prefix="forge-join-") as root:
        work = Path(root)
        count = 0

        def run(name, lookup=b"k\tname\n", source=b"k\tvalue\n", args=PATHS,
                *, data=b"", stdout=b"", stderr=b"", status=0, output=SAVED):
            nonlocal count
            for binary in binaries:
                files = {"lookup.tsv": lookup, "input.tsv": source, "joined.tsv": SAVED}
                for item, content in files.items():
                    (work/item).write_bytes(content)
                proc = subprocess.run([binary, *args], cwd=work, input=data, capture_output=True, timeout=30)
                final = (work/"joined.tsv").read_bytes()
                entries = sorted(x.name for x in work.iterdir())
                actual = proc.returncode, proc.stdout, proc.stderr, final, entries
                want = status, stdout, stderr, output, sorted(files)
                if actual != want:
                    raise RuntimeError(f"{name}, {binary}: got {actual!r}, want {want!r}")
            count += 1
            print(f"matched {name}", flush=True)

        run("missing args", args=(), status=2, stderr=USAGE)
        run("help", args=("--help",), stdout=USAGE)
        run("unknown flag", args=("--x",), status=2,
            stderr=b"join: invalid option at argument 1: --x (code 3)\n"+USAGE)
        run("duplicate flag", args=("--skip-missing","--skip-missing",*PATHS), status=2,
            stderr=b"join: invalid option at argument 2: --skip-missing (code 4)\n"+USAGE)
        run("exact UTF-8/CRLF/order/repeated input and empty value",
            lookup="x\t雪\r\ny\t\n".encode(), source=b"y\t1\r\nx\t2\nx\t",
            output="y\t1\t\nx\t2\t雪\nx\t\t雪\n".encode())
        run("stdin", args=("lookup.tsv","-","joined.tsv"), data=b"k\tstdin\n", output=b"k\tstdin\tname\n")
        run("empty input", source=b"", output=b"")
        run("unknown key after valid row preserves output", source=b"k\tfirst\nK\tlater\n", status=2,
            stderr=b"join: input.tsv:2: unknown key at column 1\n")
        run("skip unknown key", source=b"k\tfirst\nK\tlater\n",
            args=("--skip-missing",*PATHS), output=b"k\tfirst\tname\n")
        run("end of options", args=("--",*PATHS), output=b"k\tvalue\tname\n")
        run("duplicate lookup", lookup=b"k\tname\nk\tother\n", status=2,
            stderr=b"join: lookup.tsv:2: duplicate key at column 1\n")
        run("empty input key", source=b"\tbad\n", status=2,
            stderr=b"join: input.tsv:1: empty key at column 1\n")
        run("malformed extra columns", source=b"k\tx\tx\n", status=2,
            stderr=b"join: input.tsv:1: too many columns at column 3, byte 3\n")
        run("malformed NUL", source=b"k\tx\x00\n", status=2,
            stderr=b"join: input.tsv:1: NUL or embedded line terminator at column 2, byte 3\n")
        run("field byte limit", source=b"k\t"+b"x"*2049+b"\n", status=2,
            stderr=b"join: input.tsv:1: field exceeds byte limit at column 2, byte 2050\n")
        run("line byte limit", source=b"k\t"+b"x"*4095+b"\n", status=2,
            stderr=b"join: input.tsv:1: line exceeds 4096 bytes\n")
        run("missing lookup", args=("missing.tsv","input.tsv","joined.tsv"), status=2,
            stderr=b"join: missing.tsv: cannot open lookup table\n")
        run("bad output destination", args=("lookup.tsv","input.tsv","absent/output.tsv"), status=2,
            stderr=b"join: absent/output.tsv: cannot stage output\n")
        keys = [f"{i:04d}".encode() for i in range(8192)]
        many = b"".join(k+b"\tvalue\n" for k in keys)
        last = keys[-1]
        run("8192 lookup records", lookup=many, source=last+b"\tx\n", output=last+b"\tx\tvalue\n")
        run("8193 lookup records", lookup=many+b"extra\tv\n", status=2,
            stderr=b"join: lookup.tsv:8193: lookup row limit exceeded (8192)\n")
        big_count = 4194304//2054+1
        many_bytes = b"".join(f"{i:04d}".encode()+b"\t"+b"x"*2048+b"\n" for i in range(big_count))
        run("lookup byte budget", lookup=many_bytes, status=2,
            stderr=f"join: lookup.tsv:{big_count}: lookup record budget exceeded (4 MiB)\n".encode())
        lookup = {f"K{i}":f"имя-{i}" for i in range(381)}
        cases = [(f"K{(i*67+11)%381}",f"order-{i}") for i in range(12500)]
        run("12500 independently joined input rows", lookup="".join(f"{a}\t{b}\n" for a,b in lookup.items()).encode(),
            source="".join(f"{a}\t{b}\n" for a,b in cases).encode(),
            output="".join(f"{a}\t{b}\t{lookup[a]}\n" for a,b in cases).encode())
        print(f"{count} scenarios matched against independent expected results")

if __name__=="__main__":
    if len(sys.argv)<2:
        raise SystemExit("usage: compare.py BIN [BIN ...]")
    compare([str(Path(p).resolve(strict=True)) for p in sys.argv[1:]])
