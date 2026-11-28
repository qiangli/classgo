#!/usr/bin/env python3
"""Run the AOC weekly-summary shaping scenario once on a claimed Linux gate lane.

Same pattern as Bashy's group-shaping end-to-end gate: one disposable
`bashy oci` container per attempt, networking disabled, every tool and the
ClassGo checkout mounted read-only, a fresh home owned by the image's
unprivileged user. The raw log stays on the lane; /out receives only the
scrubbed summary and the browser captures.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import uuid

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]  # the ClassGo checkout that holds shapeware/
PASS = "PASS aoc weekly-summary shaping"
FORBIDDEN = [r"/root\b", r"/home/", r"/Users/", r"/mnt/", r"/tmp/", r"\.local\b", r"(?i)\b(?:https?://)(?!127\.0\.0\.1\b)[^/\s]+",
             r"@example\.invalid", r"\b[0-9a-f]{48}\b", r"BEGIN [A-Z ]*PRIVATE KEY", r"Bearer "]


def digest(path):
    with open(path, "rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--evidence", type=Path, required=True, help="new raw log file (kept on the lane)")
    parser.add_argument("--out", type=Path, required=True, help="new directory for the scrubbed public outputs")
    args = parser.parse_args()
    if sys.platform != "linux" or os.environ.get("AOC_GATE") != "1":
        parser.error("run on a claimed Linux gate lane with AOC_GATE=1")
    bindir = Path(os.environ["AOC_BIN"]).resolve()
    tools = Path(os.environ["AOC_TOOLS"]).resolve()
    bashy_src = Path(os.environ["AOC_BASHY_SRC"]).resolve()
    lock = dict(line.split("=", 1) for line in (bashy_src / "tools/bashy-build/image.lock").read_text().splitlines()
                if line and not line.startswith("#"))
    oci = [str(bindir / "bashy"), "oci"]
    name = "aoc-weekly-summary-" + uuid.uuid4().hex
    args.out.mkdir(parents=True)
    args.out.chmod(0o777)  # written by the image's unprivileged user
    args.evidence.parent.mkdir(parents=True, exist_ok=True)
    with args.evidence.open("x") as log:
        def record(message):
            print(message, file=log, flush=True)
            print(message, flush=True)

        for path in (Path(__file__), HERE / "sandbox.py"):
            record(f"{path.name} sha256={digest(path)}")
        record("classgo commit " + subprocess.check_output(["git", "-C", str(ROOT), "rev-parse", "HEAD"], text=True).strip())
        record("bashy commit " + (bindir / "bashy.commit").read_text().strip())
        record("outpost version " + (bindir / "outpost.version").read_text().strip())
        image = lock["base_image"]
        info = subprocess.check_output(oci + ["image", "inspect", "--format", "{{.Digest}} {{.Id}}", image],
                                       text=True, timeout=60).split()
        record(f"image {image} {' '.join(info)}")
        if len(info) != 2 or info[0] != lock["base_digest"]:
            raise RuntimeError("cached base image differs from image.lock")
        git = shutil.which("git")
        if not git:
            raise RuntimeError("the gate lane needs an Ubuntu-compatible git executable")
        mounts = {"/fixture": HERE, "/classgo": ROOT, "/python": Path(os.environ["AOC_PYTHON"]),
                  "/tools/git": Path(git), "/tools/node": tools / "node", "/tools/chrome": tools / "chrome",
                  "/tools/fonts": tools / "fonts"}
        for tool in ("bashy", "outpost"):
            record(f"{tool} sha256={digest(bindir / tool)}")
            mounts["/tools/" + tool] = bindir / tool
        record(f"node sha256={digest(tools / 'node/bin/node')}")
        record(f"browser sha256={digest(tools / 'chrome/shell/chrome-headless-shell')}")
        argv = oci + ["run", "--rm", "--name", name, "--pull=never", "--network=none",
                      "--cap-drop=all", "--security-opt=no-new-privileges", "--cpus=4", "--shm-size=256m",
                      "--entrypoint=/python/bin/python3", "-w", "/tmp"]
        for dest, source in mounts.items():
            argv.extend(["-v", f"{source.resolve(strict=True)}:{dest}:ro"])
        argv.extend(["-v", f"{args.out.resolve()}:/out"])
        try:
            proc = subprocess.run(argv + [info[1], "-u", "/fixture/sandbox.py"],
                                  stdout=log, stderr=subprocess.STDOUT, timeout=1500)
            if proc.returncode or PASS not in args.evidence.read_text().splitlines():
                raise RuntimeError(f"scenario failed (exit {proc.returncode}), see {args.evidence}")
        finally:
            subprocess.run(oci + ["rm", "-f", "--ignore", name], stdout=log, stderr=subprocess.STDOUT,
                           timeout=60, check=True)
        leaks = []
        for path in sorted(args.out.iterdir()):
            if path.suffix in (".json", ".txt"):
                text = path.read_text()
                leaks += [f"{path.name}: {pat}" for pat in FORBIDDEN if re.search(pat, text)]
        if leaks:
            raise RuntimeError("public outputs are not scrubbed: " + "; ".join(leaks))
        summary = json.loads((args.out / "summary.json").read_text())
        record(f"{PASS}; {len(summary['steps'])} assertions; outputs {args.out}")


if __name__ == "__main__":
    main()
