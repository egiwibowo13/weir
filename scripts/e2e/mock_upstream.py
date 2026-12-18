"""Fake model provider for the end to end test. Test only, never shipped.

POST /cloud/v1/chat/completions and /local/v1/chat/completions answer with an
echo of the last user message. GET /_last/<cloud|local> returns the last body
that arrived there, so the test can check what Weir forwarded.
"""

import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

LAST = {}


class Handler(BaseHTTPRequestHandler):
    def _send(self, status, body):
        data = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):  # noqa: N802
        parts = self.path.strip("/").split("/")
        if parts[0] == "_last" and len(parts) == 2:
            self._send(200, LAST.get(parts[1], {}))
        elif self.path == "/healthz":
            self._send(200, {"ok": True})
        else:
            self._send(404, {"error": "not found"})

    def do_DELETE(self):  # noqa: N802
        LAST.clear()
        self._send(200, {"ok": True})

    def do_POST(self):  # noqa: N802
        parts = self.path.strip("/").split("/")
        if len(parts) != 4 or parts[0] not in ("cloud", "local") or parts[2:] != ["chat", "completions"]:
            self._send(404, {"error": "not found"})
            return
        raw = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        body = json.loads(raw or b"{}")
        LAST[parts[0]] = body
        user = [m for m in body.get("messages", []) if m.get("role") == "user"]
        content = user[-1].get("content", "") if user else ""
        self._send(
            200,
            {
                "id": "chatcmpl-e2e",
                "object": "chat.completion",
                "created": 1,
                "model": body.get("model", ""),
                "choices": [
                    {
                        "index": 0,
                        "message": {"role": "assistant", "content": "echo: " + str(content)},
                        "finish_reason": "stop",
                    }
                ],
                "usage": {"prompt_tokens": 5, "completion_tokens": 5, "total_tokens": 10},
            },
        )

    def log_message(self, *_args):
        pass


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 9000), Handler).serve_forever()
