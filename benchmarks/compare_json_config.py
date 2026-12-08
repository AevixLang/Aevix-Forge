"""Measure checked practical JSON Config builds and execution separately."""
import argparse, json, os, pathlib, random, resource, statistics, subprocess, tempfile, time
p=argparse.ArgumentParser()
p.add_argument("--forge",required=True)
p.add_argument("--reference",required=True)
p.add_argument("--ref-forge",required=True)
p.add_argument("--ref-aevix",required=True)
p.add_argument("--rounds",type=int,default=11)
p.add_argument("--seed",type=int,required=True)
p.add_argument("--out",required=True)
a=p.parse_args()
rng=random.Random(a.seed)
ref=pathlib.Path(a.reference).resolve()
source=ref/"examples/json-config-check"
tools=ref/"backend/build"
forge=pathlib.Path(a.forge).resolve()
env={**os.environ,"AEVIX_OBJECT_CACHE":"0"}
def sample(argv, wd):
    before=resource.getrusage(resource.RUSAGE_CHILDREN)
    start=time.perf_counter_ns()
    run=subprocess.run(argv,cwd=wd,env=env,capture_output=True,timeout=60)
    wall=(time.perf_counter_ns()-start)/1e6
    after=resource.getrusage(resource.RUSAGE_CHILDREN)
    cpu=(after.ru_utime+after.ru_stime-before.ru_utime-before.ru_stime)*1000
    return run, {"wall_ms":wall,"cpu_ms":cpu}
def invocation(kind,out):
    if kind=="forge":
        return [forge,"-program","-frontend",tools/"aevix-frontend","-sema",tools/"aevix-sema",
                "-stdlib",ref/"stdlib","-o",out,source/"main.aev"]
    return [ref/"aevix","build","--mode","release","-o",out]
def order():
    names=["forge","llvm"]
    rng.shuffle(names)
    return names
def summarize(samples):
    return {k:{"median_wall_ms":statistics.median(x["wall_ms"] for x in v),
               "median_cpu_ms":statistics.median(x["cpu_ms"] for x in v),
               "samples":v} for k,v in samples.items()}
with tempfile.TemporaryDirectory() as d:
    w=pathlib.Path(d)
    value={f"row_{i:04d}":{"name":"雪","count":i,"flag":i%2==0,"note":"Aevix data"} for i in range(2300)}
    data=json.dumps(value,ensure_ascii=False,separators=(",",":")).replace('},"row_','},\n"row_').encode()
    if not 100000<len(data)<262144 or data.count(b"\n")>=4096: raise ValueError(len(data))
    good=w/"good.json"; good.write_bytes(data)
    bad=w/"bad.json"; bad.write_bytes(data+b"~")
    names=("forge","llvm")
    builds={k:[] for k in names}
    runs={label:{k:[] for k in names} for label in ("valid","invalid")}
    outputs={}
    exe={k:w/k for k in names}
    for k in order(): # warm build, not recorded
        result,_=sample(invocation(k,exe[k]),source)
        if result.returncode: raise RuntimeError(result.stderr.decode(errors="replace"))
    for label,path,status in (("valid",good,0),("invalid",bad,1)):
        for k in order():
            result,_=sample([exe[k],path],source)
            got=(result.returncode,result.stdout,result.stderr)
            if got[0]!=status or label in outputs and got!=outputs[label]:
                raise RuntimeError((label,k,got,outputs.get(label)))
            outputs[label]=got
    for i in range(a.rounds):
        for k in order():
            result,t=sample(invocation(k,w/f"{k}-build-{i}"),source)
            if result.returncode: raise RuntimeError(result.stderr.decode(errors="replace"))
            builds[k].append(t)
    for label,path in (("valid",good),("invalid",bad)):
        for _ in range(a.rounds):
            for k in order():
                result,t=sample([exe[k],path],source)
                if (result.returncode,result.stdout,result.stderr)!=outputs[label]:
                    raise RuntimeError((label,k,result))
                runs[label][k].append(t)
    pathlib.Path(a.out).write_text(json.dumps({"forge":a.ref_forge,"aevix":a.ref_aevix,
        "rounds":a.rounds,"seed":a.seed,"bytes":len(data),"build":summarize(builds),
        "run":{k:summarize(v) for k,v in runs.items()}},indent=2)+"\n")
