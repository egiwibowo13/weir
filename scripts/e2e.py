#!/usr/bin/env python3
"""End to end smoke test of the Compose stack.

Starts the stack from deploy/compose with a fake upstream provider, creates an
application and keys through the admin API, then checks the data plane with the
OpenAI Python SDK: plain request, email (tokenized), NIK (kept local), secret
(blocked), wrong key and rate limit.

Needs Docker with Compose v2.24 or newer, and `pip install openai`.
Use --keep to leave the stack running and --no-up to reuse a running stack.
"""

import argparse
import http.cookiejar
import json
import os
import re
import secrets
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from base64 import b64encode
from pathlib import Path

import openai

ROOT = Path(__file__).resolve().parent.parent
COMPOSE_DIR = ROOT / "deploy" / "compose"
DATA = os.environ.get("WEIR_E2E_DATA_URL", "http://127.0.0.1:8080")
ADMIN = os.environ.get("WEIR_E2E_ADMIN_URL", "http://127.0.0.1:8081")
MOCK = os.environ.get("WEIR_E2E_MOCK_URL", "http://127.0.0.1:9000")
PROJECT = "weir-e2e"

failures = []


def check(name, ok, detail=""):
    print(("PASS " if ok else "FAIL ") + name + (f" ({detail})" if detail and not ok else ""))
    if not ok:
        failures.append(name)


def compose(env_file, *args, capture=False):
    cmd = [
        "docker", "compose", "-p", PROJECT, "--env-file", str(env_file),
        "-f", str(COMPOSE_DIR / "docker-compose.yml"),
        "-f", str(ROOT / "scripts" / "e2e" / "compose.e2e.yml"),
        *args,
    ]
    return subprocess.run(cmd, check=True, text=True, capture_output=capture, cwd=COMPOSE_DIR)


def wait_for(url, timeout=180):
    deadline = time.time() + timeout
    while time.time() < deadline:
        try:
            with urllib.request.urlopen(url, timeout=3) as resp:
                if resp.status == 200:
                    return
        except (urllib.error.URLError, OSError):
            pass
        time.sleep(2)
    raise SystemExit(f"timeout waiting for {url}")


class Admin:
    """Minimal admin API client with the session cookie and CSRF header."""

    def __init__(self):
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        self.csrf = ""

    def call(self, method, path, body=None):
        data = json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request(ADMIN + "/admin/v1" + path, data=data, method=method)
        req.add_header("Content-Type", "application/json")
        if self.csrf:
            req.add_header("X-CSRF-Token", self.csrf)
        try:
            with self.opener.open(req, timeout=15) as resp:
                raw = resp.read()
        except urllib.error.HTTPError as err:
            raise SystemExit(f"admin {method} {path}: {err.code}") from err
        out = json.loads(raw) if raw else {}
        if isinstance(out, dict) and "csrf_token" in out:
            self.csrf = out["csrf_token"]
        return out


def mock(method, path):
    req = urllib.request.Request(MOCK + path, method=method)
    with urllib.request.urlopen(req, timeout=5) as resp:
        return json.loads(resp.read())


def last_content(side):
    msgs = mock("GET", "/_last/" + side).get("messages", [])
    return "\n".join(str(m.get("content", "")) for m in msgs)


def setup_token(env_file):
    deadline = time.time() + 60
    while time.time() < deadline:
        logs = compose(env_file, "logs", "--no-color", "weir", capture=True).stdout
        found = re.search(r'setup_token"?[=:]\s*"?([A-Za-z0-9_\-]+)', logs)
        if found:
            return found.group(1)
        time.sleep(2)
    raise SystemExit("setup token not found in the weir logs")


def client(key):
    return openai.OpenAI(base_url=DATA + "/v1", api_key=key, max_retries=0)


def chat(key, text, route="chat_default"):
    """Returns the raw response so the Weir headers can be read."""
    return client(key).chat.completions.with_raw_response.create(
        model=route, messages=[{"role": "user", "content": text}]
    )


def run_checks(admin, token):
    admin.call("POST", "/setup", {
        "setup_token": token, "email": "admin@example.test", "name": "E2E Admin", "password": secrets.token_urlsafe(18),
    })
    app = admin.call("POST", "/applications", {"name": "e2e", "mode": "balanced"})
    limited = admin.call("POST", "/applications", {"name": "e2e-limited", "mode": "balanced", "rpm_limit": 2})
    key = admin.call("POST", f"/applications/{app['id']}/keys", {"name": "e2e", "kind": "live"})["key"]
    limited_key = admin.call("POST", f"/applications/{limited['id']}/keys", {"name": "e2e", "kind": "live"})["key"]

    # 1. Plain request passes through unchanged.
    mock("DELETE", "/")
    raw = chat(key, "What is the capital of France?")
    reply = raw.parse().choices[0].message.content
    check("plain: allowed", raw.headers.get("X-Weir-Decision") == "allowed", raw.headers.get("X-Weir-Decision"))
    check("plain: forwarded", "capital of France" in last_content("cloud"))
    check("plain: reply", reply.startswith("echo: "))
    check("plain: request id", bool(raw.headers.get("X-Weir-Request-Id")))

    # 2. Email is tokenized upstream and restored for the caller.
    mock("DELETE", "/")
    email = "rina.wijaya@contoh.example"
    raw = chat(key, f"Please write to {email} about the invoice")
    reply = raw.parse().choices[0].message.content
    sent = last_content("cloud")
    check("email: masked", raw.headers.get("X-Weir-Decision") == "masked", raw.headers.get("X-Weir-Decision"))
    check("email: not sent upstream", email not in sent and "<<EMAIL_" in sent)
    check("email: restored in reply", email in reply)

    # 3. NIK goes to the local model.
    mock("DELETE", "/")
    raw = chat(key, "NIK saya 3171012501900001, tolong cek data ini")
    check("nik: kept local", raw.headers.get("X-Weir-Decision") == "kept_local", raw.headers.get("X-Weir-Decision"))
    check("nik: local upstream", "3171012501900001" in last_content("local"))
    check("nik: not sent to cloud", last_content("cloud") == "")

    # 4. Credentials are blocked.
    mock("DELETE", "/")
    try:
        chat(key, "token ghp_" + "a1B2c3D4e5F6g7H8i9J0k1L2m3N4o5P6q7R8")
        check("secret: blocked", False, "no error")
    except openai.PermissionDeniedError as err:
        code = (err.body or {}).get("code") if isinstance(err.body, dict) else None
        check("secret: blocked", code == "blocked_by_policy", str(code))
    check("secret: not sent upstream", last_content("cloud") == "" and last_content("local") == "")

    # 5. Wrong key.
    try:
        chat("wr_live_" + "0" * 32, "hello")
        check("wrong key: 401", False, "no error")
    except openai.AuthenticationError as err:
        code = (err.body or {}).get("code") if isinstance(err.body, dict) else None
        check("wrong key: 401", code == "invalid_api_key", str(code))

    # 6. Rate limit: 2 requests per minute.
    limited_seen = None
    for _ in range(6):
        try:
            chat(limited_key, "hello")
        except openai.RateLimitError as err:
            limited_seen = err
            break
    code = (limited_seen.body or {}).get("code") if limited_seen and isinstance(limited_seen.body, dict) else None
    check("rate limit: 429", code == "rate_limited", str(code))
    check("rate limit: retry after", bool(limited_seen and limited_seen.response.headers.get("Retry-After")))

    # 7. Activity holds types and counts only, never the values.
    time.sleep(3)
    page = admin.call("GET", "/events?limit=50")
    dump = json.dumps(page)
    check("audit: events recorded", len(page.get("data", [])) >= 5, str(len(page.get("data", []))))
    check("audit: no values", email not in dump and "3171012501900001" not in dump)
    verify = admin.call("POST", "/events/verify", {})
    check("audit: chain ok", verify.get("ok") is True, json.dumps(verify))


def main():
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--keep", action="store_true", help="leave the stack running")
    parser.add_argument("--no-up", action="store_true", help="reuse a running stack")
    args = parser.parse_args()

    tmp = tempfile.TemporaryDirectory()
    env_file = Path(tmp.name) / ".env"
    env_file.write_text(
        f"POSTGRES_PASSWORD={secrets.token_hex(12)}\n"
        f"WEIR_MASTER_KEY={b64encode(secrets.token_bytes(32)).decode()}\n"
    )
    try:
        if not args.no_up:
            compose(env_file, "up", "-d", "--build", "--wait", "--wait-timeout", "600")
        wait_for(DATA + "/readyz")
        wait_for(MOCK + "/healthz")
        run_checks(Admin(), setup_token(env_file))
    except subprocess.CalledProcessError as err:
        print((err.stderr or "")[-2000:], file=sys.stderr)
        failures.append("compose")
    finally:
        if not args.keep and not args.no_up:
            try:
                compose(env_file, "down", "-v", "--remove-orphans")
            except subprocess.CalledProcessError:
                pass
        tmp.cleanup()
    if failures:
        print(f"\n{len(failures)} failed: {', '.join(failures)}")
        return 1
    print("\nall checks passed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
