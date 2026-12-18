#!/usr/bin/env python3
"""Load test of the gateway overhead against the fake upstream.

Starts the e2e Compose stack (scripts/e2e), creates an application without a
rate limit, then runs k6 twice at the same arrival rate: directly against the
fake upstream (baseline) and through Weir. Overhead is the difference of the
p95 latencies. Targets: overhead p95 < 20 ms and at least 500 req/s sustained.

Needs Docker with Compose v2.24 or newer and k6 on PATH. Standard library only.
Use --no-up to reuse a running stack and --keep to leave it running.
"""

import argparse
import json
import os
import secrets
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from base64 import b64encode
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import e2e_lib  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "scripts" / "loadtest" / "chat.js"
TARGET_P95_MS = 20.0
TARGET_RPS = 500.0


def run_k6(name, url, key, rate, duration, prompt, outdir):
    out = outdir / f"{name}.json"
    env = {"URL": url, "RATE": str(rate), "DURATION": duration, "PROMPT": prompt}
    if key:
        env["KEY"] = key
    cmd = ["k6", "run", "--quiet", "--summary-export", str(out)]
    for k, v in env.items():
        cmd += ["-e", f"{k}={v}"]
    cmd.append(str(SCRIPT))
    subprocess.run(cmd, check=False, stdout=subprocess.DEVNULL)
    summary = json.loads(out.read_text())["metrics"]
    dur = summary["http_req_duration"]
    failed = summary.get("http_req_failed", {})
    return {
        # Count over the scenario duration. k6's own rate also counts the graceful stop.
        "rps": summary["http_reqs"]["count"] / float(duration.rstrip("s")),
        "avg": dur["avg"],
        "p50": dur["med"],
        "p95": dur["p(95)"],
        "p99": dur["p(99)"],
        "max": dur["max"],
        "failed": failed.get("value", failed.get("rate", 0.0)),
    }


def show(label, r):
    print(
        f"{label:<28} rps={r['rps']:7.1f} avg={r['avg']:6.2f} p50={r['p50']:6.2f} "
        f"p95={r['p95']:6.2f} p99={r['p99']:6.2f} max={r['max']:7.2f} ms failed={r['failed'] * 100:.2f}%"
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--rate", type=int, default=500, help="arrival rate in req/s")
    parser.add_argument("--duration", default="30s", help="whole seconds, for example 30s")
    parser.add_argument("--keep", action="store_true")
    parser.add_argument("--no-up", action="store_true")
    args = parser.parse_args()
    if not shutil.which("k6"):
        raise SystemExit("k6 not found on PATH")

    tmp = tempfile.TemporaryDirectory()
    env_file = Path(tmp.name) / ".env"
    env_file.write_text(
        f"POSTGRES_PASSWORD={secrets.token_hex(12)}\n"
        f"WEIR_MASTER_KEY={b64encode(secrets.token_bytes(32)).decode()}\n"
    )
    outdir = Path(tmp.name)
    rc = 1
    mock_bin = ROOT / "scripts" / "loadtest" / "bin" / "mock"
    mock_bin.parent.mkdir(parents=True, exist_ok=True)
    subprocess.run(
        ["go", "build", "-o", str(mock_bin), "./scripts/loadtest/mock"],
        check=True, cwd=ROOT, env={**os.environ, "CGO_ENABLED": "0"},
    )
    e2e_lib.EXTRA_FILES.append(ROOT / "scripts" / "loadtest" / "compose.loadtest.yml")
    # The baseline runs the same mock on the host, so it avoids the Docker port proxy.
    host_mock = subprocess.Popen([str(mock_bin), "-addr", "127.0.0.1:9100"])
    try:
        if not args.no_up:
            e2e_lib.compose(env_file, "up", "-d", "--build", "--wait", "--wait-timeout", "600")
        e2e_lib.wait_for(e2e_lib.DATA + "/readyz")
        e2e_lib.wait_for(e2e_lib.MOCK + "/healthz")
        admin = e2e_lib.Admin()
        admin.call("POST", "/setup", {
            "setup_token": e2e_lib.setup_token(env_file), "email": "load@example.test",
            "name": "Load", "password": secrets.token_urlsafe(18),
        })
        app = admin.call("POST", "/applications", {"name": "load", "mode": "balanced"})
        key = admin.call("POST", f"/applications/{app['id']}/keys", {"name": "load", "kind": "live"})["key"]

        direct_url = "http://127.0.0.1:9100/cloud/v1/chat/completions"
        weir_url = e2e_lib.DATA + "/v1/chat/completions"
        plain = "Summarize the quarterly planning notes in two sentences."
        pii = "Please write to rina.wijaya@contoh.example about the invoice for the quarterly planning notes."

        # Warm up connections and caches.
        run_k6("warm", weir_url, key, 100, "5s", plain, outdir)

        base = run_k6("baseline", direct_url, "", args.rate, args.duration, plain, outdir)
        through = run_k6("weir_plain", weir_url, key, args.rate, args.duration, plain, outdir)
        masked = run_k6("weir_masked", weir_url, key, args.rate, args.duration, pii, outdir)

        show("direct to upstream", base)
        show("through Weir (plain)", through)
        show("through Weir (email masked)", masked)
        ok = True
        for label, r in (("plain", through), ("masked", masked)):
            overhead = r["p95"] - base["p95"]
            good = overhead < TARGET_P95_MS and r["rps"] >= TARGET_RPS * 0.99 and r["failed"] < 0.001
            ok = ok and good
            print(f"overhead p95 ({label}): {overhead:.2f} ms (target < {TARGET_P95_MS:.0f}) -> {'PASS' if good else 'FAIL'}")
        rc = 0 if ok else 1
    except subprocess.CalledProcessError as err:
        print((err.stderr or "")[-2000:], file=sys.stderr)
    finally:
        host_mock.terminate()
        if not args.keep and not args.no_up:
            try:
                e2e_lib.compose(env_file, "down", "-v", "--remove-orphans")
            except subprocess.CalledProcessError:
                pass
        tmp.cleanup()
    return rc


if __name__ == "__main__":
    sys.exit(main())
