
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

p=argparse.ArgumentParser()
p.add_argument("--driver",type=Path,required=True)
p.add_argument("--source",type=Path,required=True)
p.add_argument("--reference",type=Path,required=True)
p.add_argument("--forge-sha",required=True)
p.add_argument("--release-sha",required=True)
p.add_argument("--seed",type=int,required=True)
p.add_argument("--rounds",type=int,default=11)
p.add_argument("--out",type=Path,required=True)
a=p.parse_args()
rng=random.Random(a.seed)
r=a.reference.resolve()
source=a.source.resolve()
env={**os.environ,"AEVIX_OBJECT_CACHE":"0"}

def order():
    pair=["forge","llvm"]
    rng.shuffle(pair)
    return pair

def sample(args, wd):
    before=resource.getrusage(resource.RUSAGE_CHILDREN)
    now=time.perf_counter_ns()
    run=subprocess.run(args,cwd=wd,env=env,capture_output=True,timeout=60)
    wall=(time.perf_counter_ns()-now)/1e6
    end=resource.getrusage(resource.RUSAGE_CHILDREN)
    cpu=(end.ru_utime+end.ru_stime-before.ru_utime-before.ru_stime)*1000
    return run,(wall,cpu)

def build(kind,out):
    if kind=="forge":
        return [a.driver,"-program","-frontend",r/"backend/build/aevix-frontend",
                "-sema",r/"backend/build/aevix-sema","-stdlib",r/"stdlib",
                "-workspace",source.parent,"-o",out,source/"main.aev"]
    return [r/"aevix","build","--mode","release","-o",out]

rows=[f"product-{i:04d}	value {13*i%113} 雪".encode() for i in range(8192)]
expected=b"AEVIX-CATALOG-1\n"+b"\n".join(rows)+b"\n"
rowbytes=sum(map(len,rows))
perm=rows[:]
random.Random(145).shuffle(perm)
workloads=("build","import","find","stats")
results={task:{kind:[] for kind in ("forge","llvm")} for task in workloads}
with tempfile.TemporaryDirectory(prefix="forge-catalog-bench-") as directory:
    d=Path(directory)
    source_dir=d/"inputs"
    source_dir.mkdir()
    for i in range(8):
        (source_dir/f"{i}.tsv").write_bytes(b"\n".join(perm[i*1024:(i+1)*1024])+b"\n")
    index=d/"stable-index"
    index.write_bytes(expected)

    def verify(done, task, stdout):
        if (done.returncode,done.stdout,done.stderr)!=(0,stdout,b""):
            raise RuntimeError((task,done.returncode,done.stdout,done.stderr))
    def one(task, kind, i):
        if task=="build":
            result,t=sample(build(kind,d/f"{kind}-{i}"),source)
            if result.returncode or not (d/f"{kind}-{i}").is_file():
                raise RuntimeError((kind,result.stderr.decode(errors="replace")))
            return t
        exe=d/f"{kind}--1"
        if task=="import":
            out=d/"index-current"
            result,t=sample([exe,"import",source_dir,out],d)
            verify(result,task,b"")
            if out.read_bytes()!=expected:
                raise RuntimeError("index differs from stable oracle")
            out.unlink()
            return t
        if task=="find":
            result,t=sample([exe,"find",index,"product-8191"],d)
            verify(result,task,rows[-1].split(b"\t",1)[1]+b"\n")
        else:
            result,t=sample([exe,"stats",index],d)
            verify(result,task,f"records=8192\nrecord_bytes={rowbytes}\n".encode())
        return t

    for task in workloads:
        for kind in order():
            one(task,kind,-1)
    sizes={kind:(d/f"{kind}--1").stat().st_size for kind in ("forge","llvm")}
    for task in workloads:
        for i in range(a.rounds):
            for kind in order():
                results[task][kind].append(one(task,kind,i))
    data={}
    for task in workloads:
        data[task]={}
        for kind,samples in results[task].items():
            data[task][kind]={"median_wall_ms":statistics.median(v[0] for v in samples),
                              "median_cpu_ms":statistics.median(v[1] for v in samples),
                              "samples":samples}
        left,right=(results[task][k] for k in ("forge","llvm"))
        data[task]["paired_median_wall_ratio"]=statistics.median(f[0]/l[0] for f,l in zip(left,right))
        data[task]["paired_median_cpu_ratio"]=statistics.median(f[1]/l[1] for f,l in zip(left,right))
    a.out.write_text(json.dumps({"forge":a.forge_sha,"aevix":a.release_sha,"seed":a.seed,
                     "rounds":a.rounds,"rows":len(rows),"record_bytes":rowbytes,
                     "sha256":hashlib.sha256(expected).hexdigest(),
                     "file_sizes":sizes,"metrics":data},indent=2)+"\n")
    for task,metric in data.items():
        f,l=metric["forge"],metric["llvm"]
        print(f"{task}: {f['median_wall_ms']:.3f}/{l['median_wall_ms']:.3f} ms wall, "
              f"{f['median_cpu_ms']:.3f}/{l['median_cpu_ms']:.3f} ms CPU; "
              f"paired wall {metric['paired_median_wall_ratio']:.3f}",flush=True)
