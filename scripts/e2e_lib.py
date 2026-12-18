"""Helpers to run the e2e Compose stack without the OpenAI SDK. Used by scripts/loadtest.py."""

import http.cookiejar
import json
import os
import re
import subprocess
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
COMPOSE_DIR = ROOT / "deploy" / "compose"
DATA = os.environ.get("WEIR_E2E_DATA_URL", "http://127.0.0.1:8080")
ADMIN = os.environ.get("WEIR_E2E_ADMIN_URL", "http://127.0.0.1:8081")
MOCK = os.environ.get("WEIR_E2E_MOCK_URL", "http://127.0.0.1:9000")
PROJECT = "weir-e2e"
EXTRA_FILES = []  # more compose override files, appended after the e2e one


def compose(env_file, *args, capture=False):
    cmd = [
        "docker", "compose", "-p", PROJECT, "--env-file", str(env_file),
        "-f", str(COMPOSE_DIR / "docker-compose.yml"),
        "-f", str(ROOT / "scripts" / "e2e" / "compose.e2e.yml"),
    ]
    for extra in EXTRA_FILES:
        cmd += ["-f", str(extra)]
    cmd += list(args)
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


def setup_token(env_file):
    deadline = time.time() + 60
    while time.time() < deadline:
        logs = compose(env_file, "logs", "--no-color", "weir", capture=True).stdout
        found = re.search(r'setup_token"?[=:]\s*"?([A-Za-z0-9_\-]+)', logs)
        if found:
            return found.group(1)
        time.sleep(2)
    raise SystemExit("setup token not found in the weir logs")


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
