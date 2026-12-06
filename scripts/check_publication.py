"""Check the public dashboard from a scheduler independent of GitHub Actions."""

import argparse
from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import re
import sys
import tempfile
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener, urlopen
from uuid import uuid4


STALE_AFTER = timedelta(hours=48)
TIMEOUT = 20
MAX_EXPORT_BYTES = 16 * 1024 * 1024


def read_export(url):
    request = Request(url, headers={"Accept": "application/json", "Cache-Control": "no-cache"})
    with urlopen(request, timeout=TIMEOUT) as response:
        data = response.read(MAX_EXPORT_BYTES + 1)
    if len(data) > MAX_EXPORT_BYTES:
        raise ValueError("export exceeds the size limit")
    return json.loads(data)


def measurement(export):
    run_id = export["run_id"]
    finished_at = export["finished_at"]
    if not re.fullmatch(r"\d{4}-\d{2}-\d{2}T\d{6}Z", run_id, re.ASCII):
        raise ValueError("invalid run ID")
    datetime.strptime(run_id, "%Y-%m-%dT%H%M%SZ")
    if not re.fullmatch(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?Z", finished_at):
        raise ValueError("invalid UTC completion time")
    return run_id, datetime.fromisoformat(finished_at.replace("Z", "+00:00"))


def check(site, now):
    observation = {"site": site, "status": "unavailable"}
    try:
        run_id, finished = measurement(read_export(f"{site}/data/latest.json"))
        observation.update(run_id=run_id, finished_at=finished.isoformat())
        age = now - finished
        if age < timedelta(0):
            raise ValueError("completion time is in the future")
        if age >= STALE_AFTER:
            return dict(observation, status="stale", detail="Scan completed at least 48 hours ago")
        if measurement(read_export(f"{site}/data/runs/{run_id}.json")) != (run_id, finished):
            raise ValueError("latest and per-run exports disagree")
        return dict(observation, status="fresh")
    except (KeyError, OSError, TypeError, ValueError) as error:
        return dict(observation, detail=str(error))


def save_state(path, state):
    with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", dir=path.parent, delete=False) as file:
        tmp = Path(file.name)
        try:
            json.dump(state, file)
            file.flush()
            os.fsync(file.fileno())
            file.close()
            tmp.replace(path)
        finally:
            file.close()
            tmp.unlink(missing_ok=True)


def notify(path, observe, deliver):
    try:
        state = json.loads(path.read_text(encoding="utf-8"))
    except FileNotFoundError:
        state = {}

    def deliver_pending():
        event = state["pending"]
        deliver(event)
        if event["event"] == "recovered":
            state.clear()
        else:
            del state["pending"]
        save_state(path, state)

    if "pending" in state:
        deliver_pending()

    observation = observe()
    if observation["status"] == "fresh":
        if not state:
            return
        kind = "recovered"
    else:
        if state:
            return
        state["incident_id"] = str(uuid4())
        kind = "incident"

    state["pending"] = dict(observation, event=kind, incident_id=state["incident_id"])
    save_state(path, state)
    deliver_pending()


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def post_event(url, event):
    request = Request(url, data=json.dumps(event).encode("utf-8"), headers={
        "Content-Type": "application/json",
        "Idempotency-Key": f'{event["incident_id"]}:{event["event"]}',
    })
    with build_opener(NoRedirect()).open(request, timeout=TIMEOUT) as response:
        if not 200 <= response.status < 300:
            raise OSError("alert destination returned a non-success status")


def https_url(value):
    url = urlsplit(value)
    if url.scheme != "https" or not url.hostname or url.username is not None or url.fragment:
        raise argparse.ArgumentTypeError("expected an HTTPS URL")
    return value


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("site", type=https_url, help="public dashboard base URL")
    modes = parser.add_mutually_exclusive_group(required=True)
    modes.add_argument("--probe", action="store_true", help="print status without sending an alert")
    modes.add_argument("--state", type=Path, help="persistent incident state file")
    args = parser.parse_args()

    def observe():
        result = check(args.site.rstrip("/"), datetime.now(timezone.utc))
        print(json.dumps(result))
        return result

    if args.probe:
        return int(observe()["status"] != "fresh")
    try:
        webhook = https_url(os.environ.get("PQTRACKER_ALERT_URL", ""))
    except (argparse.ArgumentTypeError, ValueError):
        parser.error("set PQTRACKER_ALERT_URL to an HTTPS alert endpoint")
    try:
        notify(args.state, observe, lambda event: post_event(webhook, event))
    except (OSError, ValueError, TypeError, KeyError):
        # The destination URL may contain credentials. Keep it out of logs.
        print("Could not update incident state or deliver the alert. Retry with the same state file.",
              file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
