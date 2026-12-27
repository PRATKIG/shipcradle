import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

VERSION = "1"


def answer(path):
    if path == "/health":
        return 200, "ok"
    return (200, f"hello from version {VERSION}") if path == "/" else (404, "not found")


class App(BaseHTTPRequestHandler):
    def do_GET(self):
        status, text = answer(self.path)
        self.send_response(status)
        self.end_headers()
        self.wfile.write(text.encode())


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", int(os.environ.get("PORT", "8000"))), App).serve_forever()
