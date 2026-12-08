from pathlib import Path
import json
import subprocess
import sys
import tempfile

def report(rows):
    groups = {}
    for key, amount in rows:
        rec = groups.setdefault(key, {"category": key, "count": 0, "total_cents": 0})
        rec["count"] += 1
        rec["total_cents"] += amount
    return json.dumps({"rows":len(rows), "groups":list(groups.values())}, separators=(",",":")).encode()+b"\n"

def compare(binaries):
    sentinel = b"previous output retained\n"
    with tempfile.TemporaryDirectory(prefix="forge-report-") as root:
        d=Path(root)
        count=0
        def run(name, config=b"{}", rows=b"", args=("config.json","journal.tsv"), *, data=b"", stdout=b"", stderr=b"", status=0, destination=sentinel):
            nonlocal count
            for binary in binaries:
                (d/"config.json").write_bytes(config)
                (d/"journal.tsv").write_bytes(rows)
                (d/"result.json").write_bytes(sentinel)
                res=subprocess.run([binary,*args], cwd=d, input=data, capture_output=True, timeout=30)
                actual=res.returncode,res.stdout,res.stderr,(d/"result.json").read_bytes()
                want=status,stdout,stderr,destination
                if actual!=want:
                    raise RuntimeError(f"{name}, {binary}: got {actual!r}, want {want!r}")
            count += 1
            print(f"matched {name}",flush=True)
        run("missing args", args=(), status=2,
            stderr=b"Usage: aevix-report <config.json> <input.tsv|-> [output.json|-]\n")
        run("empty",stdout=report([]))
        sample=b"food\t120\nbooks\t50\nfood\t-20\n"
        expected=report([("food",120),("books",50),("food",-20)])
        run("three records",rows=sample, stdout=expected)
        run("stdin",args=("config.json","-"),data=sample,stdout=expected)
        run("stdin to atomic output",args=("config.json","-","result.json"),data=sample,destination=expected)
        run("CRLF/blank/final and signed i64 sum",rows=b"A\t2147483647\r\n\r\nA\t2147483647\r\na\t-2147483648",
            stdout=report([("A",2147483647),("A",2147483647),("a",-2147483648)]))
        run("filters, escaped category and flipped columns",
            config=b'{"category":"bo\\u006fks","amount_first":true,"min_cents":-10}',
            rows=b"2\tfood\n-20\tbooks\n79\tbooks\n-10\tbooks",
            stdout=report([("books",79),("books",-10)]))
        run("bad JSON root",config=b"[]",status=2,stderr=b"report: invalid config: expected a JSON object\n")
        run("config bound",config=b"{" + b" "*16384 + b"}",status=2,stderr=b"report: invalid config: config exceeds 16 KiB\n")
        run("wrong config type",config=b'{"amount_first":1}',status=2,
            stderr=b"report: invalid config: amount_first (boolean)\n")
        run("group count limit",config=b'{"max_groups":1}',rows=sample,status=2,
            args=("config.json","journal.tsv","result.json"),
            stderr=b"report: line 2: category count limit exceeded\n")
        run("line size bound",config=b'{"max_line_bytes":4}',rows=sample,status=2,
            stderr=b"report: line 1: line size limit exceeded\n")
        run("bad row preserves output",rows=b"valid\t42\nbad\t2147483648\n", status=2,
            args=("config.json","journal.tsv","result.json"),
            stderr=b"report: line 2: expected an ASCII category and signed i32 cents\n")
        run("missing input",args=("config.json","missing.tsv"),status=2,
            stderr=b"report: cannot open input missing.tsv\n")
        run("bad destination",rows=sample,args=("config.json","journal.tsv","missing/file"),status=2,
            stderr=b"report: cannot write completed report\n")
        keys=[f"cat-{(i*23+19)%311:03d}" for i in range(311)]
        generated = [(keys[i%len(keys)], (i*7)%41-20) for i in range(12500)]
        run("12500 rows and 311 groups", config=b'{"max_groups":512}',
            rows=b"".join(f"{key}\t{value}\n".encode() for key,value in generated),stdout=report(generated))
        print(f"{count} scenarios matched against independent expected results")

if __name__=="__main__":
    compare([str(Path(p).resolve(strict=True)) for p in sys.argv[1:]])
