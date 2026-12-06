"""Durable archive of the artifact.tar submitted to GitHub Pages."""
import argparse
import gzip
import hashlib
import json
import os
import re
import subprocess
import tarfile
import tempfile
from datetime import datetime, timezone
from pathlib import Path

REF = "refs/heads/pages-archive"
CHUNK = 8 * 1024 * 1024
DEPLOY_STEP = "Deploy archived Pages artifact"


def git(*args, data=None, env=None):
    return subprocess.check_output(["git", *args], input=data, env=env).strip()


def encode(value):
    return (json.dumps(value, sort_keys=True, indent=2) + "\n").encode()


def attempt(run, number):
    if not all(re.fullmatch(r"[1-9][0-9]*", str(v)) for v in (run, number)):
        raise ValueError("invalid run or attempt")
    return f"attempts/{run}-{number}"


class Archive:
    """A private Git index; publish all new paths in one fast-forward push."""

    def __init__(self, index):
        self.env = dict(os.environ, GIT_INDEX_FILE=str(index))
        refs = git("ls-remote", "--refs", "origin", REF)
        self.parent = None
        if refs:
            git("fetch", "--no-tags", "--depth=1", "--filter=blob:none", "origin", REF)
            self.parent = git("rev-parse", "FETCH_HEAD").decode()
        git("read-tree", self.parent or "--empty", env=self.env)

    def get(self, path):
        entry = git("ls-files", "--stage", "--", path, env=self.env)
        if entry:
            return subprocess.check_output(["git", "cat-file", "blob", entry.split()[1].decode()])
        return None

    def add(self, path, data):
        blob = git("hash-object", "-w", "--stdin", data=data).decode()
        entry = git("ls-files", "--stage", "--", path, env=self.env)
        if entry:
            if entry.split()[1].decode() != blob:
                raise ValueError(f"refusing to replace {path}")
            return
        git("update-index", "--add", "--cacheinfo", f"100644,{blob},{path}", env=self.env)

    def publish(self, message):
        tree = git("write-tree", env=self.env).decode()
        if self.parent and tree == git("rev-parse", self.parent + "^{tree}").decode():
            return
        parents = ["-p", self.parent] if self.parent else []
        commit = git("-c", "user.name=pqtracker-bot", "-c", "user.email=github-actions[bot]@users.noreply.github.com",
                     "commit-tree", tree, *parents, "-m", message).decode()
        git("push", "origin", f"{commit}:{REF}")


def prepare(archive, key, tar, metadata):
    digest = hashlib.sha256()
    chunks = []
    with tar.open("rb") as stream:
        while block := stream.read(CHUNK):
            digest.update(block)
            compressed = gzip.compress(block, mtime=0)
            name = hashlib.sha256(compressed).hexdigest()
            archive.add(f"chunks/{name}.gz", compressed)
            chunks.append(name)
    path = key + "/candidate.json"
    existing = archive.get(path)
    timestamp = (json.loads(existing)["prepared_at"] if existing else
                 datetime.now(timezone.utc).isoformat(timespec="seconds"))
    archive.add(path, encode(dict(metadata, sha256=digest.hexdigest(), chunks=chunks, prepared_at=timestamp)))
    archive.publish(f"Preserve Pages candidate {key}")


def api(path):
    out = subprocess.check_output(["gh", "api", "--paginate", "--slurp", path])
    return json.loads(out)


def confirm(archive, key, repo):
    record = json.loads(archive.get(key + "/candidate.json"))
    run, number = record["run"], record["attempt"]
    prefix = f"repos/{repo}"
    pages = api(f"{prefix}/actions/runs/{run}/attempts/{number}/jobs?per_page=100")
    matches = [(job, step) for page in pages for job in page["jobs"]
               for step in job["steps"] if step["name"] == DEPLOY_STEP]
    if len(matches) != 1 or matches[0][1]["conclusion"] != "success":
        raise ValueError("no unique successful Pages step; candidate remains unresolved")
    job, step = matches[0]
    # An environment deployment can fail after Pages succeeds, e.g. recording
    # production-state. Require the successful Pages step in every case.
    deployments = api(f"{prefix}/deployments?environment=github-pages&sha={record['workflow_sha']}&per_page=100")
    found = []
    for page in deployments:
        for deploy in page:
            if deploy["created_at"] > job["completed_at"]:
                continue
            statuses = [s for group in api(f"{prefix}/deployments/{deploy['id']}/statuses?per_page=100")
                        for s in group if s["log_url"] == job["html_url"]]
            if statuses:
                successes = [s["created_at"] for s in statuses if s["state"] == "success"]
                if not successes and job["conclusion"] == "success":
                    raise ValueError("environment success not visible yet; retry confirmation")
                found.append(dict(deployment=deploy["id"], job=job["id"],
                                  started_at=step["started_at"], succeeded_at=step["completed_at"],
                                  environment_succeeded_at=min(successes) if successes else None))
    if len(found) != 1:
        raise ValueError("no unique environment deployment matches the attempt job")
    archive.add(key + "/success.json", encode(dict(found[0], sha256=record["sha256"])))
    archive.publish(f"Confirm Pages publication {key}")


def instant(text):
    value = datetime.fromisoformat(text.replace("Z", "+00:00"))
    if value.tzinfo is None:
        raise ValueError("specify a UTC offset")
    return value


def lookup(root, when, out):
    verified = []
    pending = []
    for path in root.glob("attempts/*/candidate.json"):
        record = json.loads(path.read_bytes())
        success = path.with_name("success.json")
        if success.exists():
            event = json.loads(success.read_bytes())
            if event["sha256"] != record["sha256"]:
                raise ValueError(f"candidate digest mismatch: {path}")
            time = instant(event["succeeded_at"])
            if instant(event["started_at"]) <= when < time:
                raise ValueError("archive gap: Pages was deploying; exact origin switch time is unknown")
            if time <= when:
                verified.append((time, record, event))
        elif instant(record["prepared_at"]) <= when:
            pending.append(instant(record["prepared_at"]))
    if not verified:
        raise ValueError("archive gap: no verified publication at this time")
    latest = max(v[0] for v in verified)
    active = [v for v in verified if v[0] == latest]
    if len(active) != 1 or any(p >= latest for p in pending):
        raise ValueError("archive gap: ambiguous or unresolved intervening deployment")
    _, record, event = active[0]
    digest = hashlib.sha256()
    with tempfile.TemporaryFile() as tar:
        for name in record["chunks"]:
            if not re.fullmatch("[0-9a-f]{64}", name):
                raise ValueError("invalid chunk name")
            compressed = (root / "chunks" / (name + ".gz")).read_bytes()
            if hashlib.sha256(compressed).hexdigest() != name:
                raise ValueError("damaged archive chunk")
            block = gzip.decompress(compressed)
            digest.update(block)
            tar.write(block)
        if digest.hexdigest() != record["sha256"]:
            raise ValueError("artifact.tar SHA-256 mismatch")
        tar.seek(0)
        out.mkdir(parents=True, exist_ok=False)
        with tarfile.open(fileobj=tar) as site:
            site.extractall(out, filter="data")
    print(json.dumps({**record, **event}, indent=2))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    choices = parser.add_subparsers(dest="command", required=True)
    prep = choices.add_parser("prepare")
    prep.add_argument("tar", type=Path)
    fin = choices.add_parser("confirm")
    fin.add_argument("run")
    fin.add_argument("attempt")
    show = choices.add_parser("lookup")
    show.add_argument("archive", type=Path)
    show.add_argument("utc", type=instant)
    show.add_argument("out", type=Path)
    args = parser.parse_args()
    if args.command == "lookup":
        lookup(args.archive, args.utc, args.out)
        return
    with tempfile.TemporaryDirectory() as tmp:
        archive = Archive(Path(tmp) / "index")
        if args.command == "prepare":
            env = os.environ
            run, number = env["GITHUB_RUN_ID"], env["GITHUB_RUN_ATTEMPT"]
            prepare(archive, attempt(run, number), args.tar, dict(
                run=run, attempt=number, workflow_sha=env["GITHUB_SHA"], release=env["TAG"],
                code=env["REVISION"], register=env["INVENTORY"], raw=env["RAW_REVISION"] or None))
        else:
            confirm(archive, attempt(args.run, args.attempt), os.environ["GITHUB_REPOSITORY"])


if __name__ == "__main__":
    main()
