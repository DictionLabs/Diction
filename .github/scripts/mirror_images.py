#!/usr/bin/env python3
"""Keep the Diction Labs image mirrors on their promoted digests.

MIRROR_IMAGES is a JSON list of {name, tag, upstream, upstream_digest}. A newer source image is
reported in drift.txt and never followed. Exit 1 when the list is missing or a copy failed.
"""
import json, os, pathlib, re, subprocess, sys

REGCTL = os.environ.get("REGCTL", "regctl")
TARGETS = ["ghcr.io/dictionlabs", "docker.io/dictionlabs"]


def run(*args):
    return subprocess.run([REGCTL, *args], capture_output=True, text=True)


def digest(ref):
    r = run("image", "digest", ref)
    return r.stdout.strip() if r.returncode == 0 and r.stdout.strip() else None


def summary(line):
    print(line, flush=True)
    path = os.environ.get("GITHUB_STEP_SUMMARY")
    if path:
        with open(path, "a") as fh:
            fh.write(line + "\n")


def load_images():
    images = json.loads(os.environ.get("MIRROR_IMAGES") or "[]")
    if not images:
        sys.exit("::error::MIRROR_IMAGES is not set")
    for img in images:
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", img["upstream_digest"]):
            sys.exit(f"::error::{img['name']}:{img['tag']} has no valid digest")
    return images


def main():
    failures, drift = [], []

    summary("| image | source vs promoted | mirror action |")
    summary("|---|---|---|")

    for img in load_images():
        key = f"{img['name']}:{img['tag']}"
        pinned = img["upstream_digest"]
        source = img["upstream"].split("@")[0]
        repo = source.rsplit(":", 1)[0]

        live = digest(f"{repo}:{img['tag']}")
        if live is None:
            state = "unreachable"
            drift.append(f"{key}: source unreachable")
        elif live != pinned:
            state = f"newer image ({live[:19]}…)"
            drift.append(f"{key}: the source has a newer image.\n  promoted: {pinned}\n  live:     {live}")
        else:
            state = "matches promoted"

        actions = []
        for target in TARGETS:
            host = target.split("/")[0]
            dest = f"{target}/{img['name']}:{img['tag']}"
            current = digest(dest)
            if current == pinned:
                actions.append(f"{host}: in sync")
                continue
            if current is not None:
                drift.append(f"{key}: {dest} was moved to the promoted digest.\n  was: {current}\n  now: {pinned}")
            r = run("image", "copy", f"{repo}@{pinned}", dest)
            if r.returncode == 0 and digest(dest) == pinned:
                actions.append(f"{host}: copied")
            else:
                actions.append(f"{host}: **FAILED**")
                error = (r.stderr or r.stdout).strip()[-600:].replace(repo, "<source>")
                failures.append(f"{dest}: {error}")

        summary(f"| `{key}` | {state} | {', '.join(actions)} |")

    if drift:
        summary("\n### Changes\n")
        for d in drift:
            summary("```\n" + d + "\n```")
        pathlib.Path("drift.txt").write_text("\n\n".join(drift))

    if failures:
        summary("\n### Copy failures\n")
        for f in failures:
            summary(f"- `{f}`")
        print("::error::mirror copy failed", file=sys.stderr)
        return 1

    summary("\nAll mirrors serve their promoted digests.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
