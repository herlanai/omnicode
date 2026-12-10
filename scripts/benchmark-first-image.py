#!/usr/bin/env python3
"""Compare application startup + 100k-line open + CPU first image + PNG output.

Usage: python3 scripts/benchmark-first-image.py --binary old=/path/to/old
       --binary new=/path/to/new --output artifacts/performance/first-image.json
This is not a native input-to-screen latency or steady-frame benchmark.
"""
import argparse
import hashlib
import json
import os
import platform
import statistics
import subprocess
import tempfile
import time
from pathlib import Path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", action="append", required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--runs", type=int, default=5)
    args = parser.parse_args()
    if args.runs < 3:
        parser.error("use at least three measured samples")
    binaries = {name: Path(path).resolve() for name, path in (item.split("=", 1) for item in args.binary)}
    result = {"scope": "process startup + open + CPU first image + PNG (1440x900)",
              "platform": platform.platform(), "GOMAXPROCS": 1, "runs": args.runs,
              "warmup_runs": 1, "results": {}}
    with tempfile.TemporaryDirectory(prefix="omnicode-image-benchmark-") as temp:
        root = Path(temp)
        workspace = root / "workspace"
        workspace.mkdir()
        source = "".join(f"line {i:06d} — editor benchmark: the quick brown fox jumps over the lazy dog\n" for i in range(100000)).encode()
        document = workspace / "document.txt"
        document.write_bytes(source)
        result["document_bytes"] = len(source)
        result["document_sha256"] = hashlib.sha256(source).hexdigest()
        samples = {name: [] for name in binaries}
        for iteration in range(args.runs + 1):
            order = list(binaries)
            if iteration % 2:
                order.reverse()
            for name in order:
                # Images live outside the workspace, keeping the file tree identical.
                image = root / "image.png"
                start = time.perf_counter()
                subprocess.run([str(binaries[name]), "--screenshot", str(image), str(document)],
                               env={**os.environ, "GOMAXPROCS": "1"},
                               stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=True, timeout=45)
                elapsed = time.perf_counter() - start
                if iteration:
                    samples[name].append(elapsed * 1000)
        for name, values in samples.items():
            result["results"][name] = {"binary": str(binaries[name]),
                "sha256": hashlib.sha256(binaries[name].read_bytes()).hexdigest(),
                "milliseconds": values, "median_ms": statistics.median(values)}
            print(f"{name}: median {statistics.median(values):.2f} ms ({args.runs} samples)")
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(result, indent=2) + "\n")


if __name__ == "__main__":
    main()
