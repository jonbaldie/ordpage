"""Run from the module directory: python3 measure.py > samples.tsv"""
import re
import statistics
import subprocess
import sys
import tempfile
from pathlib import Path


def main():
    methods = [f"google-{2**d}" for d in range(1, 11)] + ["ordpage"]
    shapes = ("clustered", "sparse", "random64")
    samples = {}
    print("shape\tmethod\tround\tns/cycle\tbytes/cycle", flush=True)
    with tempfile.TemporaryDirectory() as tmp:
        binary = str(Path(tmp) / "benchmark")
        subprocess.run(["go", "test", "-c", "-o", binary], check=True)
        for i in range(7):
            for shape in shapes:
                for method in (methods if i % 2 == 0 else reversed(methods)):
                    name = f"BenchmarkCycle/{shape}/{method}"
                    output = subprocess.check_output([
                        binary, "-test.run=^$", f"-test.bench=^BenchmarkCycle$/^{shape}$/^{method}$",
                        "-test.cpu=1", "-test.benchtime=3x",
                    ], text=True)
                    match = re.search(rf"^{name}\s+3\s+(\d+) ns/op\s+(\d+) B/op", output, re.M)
                    if not match:
                        raise RuntimeError(output)
                    ns, size = map(int, match.groups())
                    print(shape, method, i+1, ns, size, sep="\t", flush=True)
                    samples.setdefault((shape, method), []).append(ns)
    for shape in shapes:
        best = min(methods[:-1], key=lambda m: statistics.median(samples[shape, m]))
        baseline, candidate = (samples[shape, m] for m in (best, "ordpage"))
        for m, times in ((best, baseline), ("ordpage", candidate)):
            print(f"{shape} {m} median {statistics.median(times)/1e6:.3f} ms "
                  f"[{min(times)/1e6:.3f}, {max(times)/1e6:.3f}]", file=sys.stderr)
        print(f"{shape} ratio {statistics.median(baseline)/statistics.median(candidate):.2f}x", file=sys.stderr)


if __name__ == "__main__":
    main()
