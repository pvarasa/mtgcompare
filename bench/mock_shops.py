"""Mock shop HTTP server for the Go-vs-Python benchmark.

Serves the existing tests/fixtures/* files at predictable paths so both
the Python and Go /search apps hit identical, deterministic responses
with no real-shop network variance.

Hareruya and Scryfall production endpoints are multi-call (unisearch
JSON → lazy HTML; pagination); the mock collapses each to a single GET
that returns the pre-rendered lazy HTML / one JSON page. Both bench apps
honor this single-step shape.

Routes (all GET; query string ignored — the fixture is the response):

  /hareruya     -> hareruya_force_of_will_lazy.html
  /scryfall     -> scryfall_force_of_will.json
  /singlestar   -> singlestar_force_of_will.html
  /tokyomtg     -> tokyomtg_force_of_will.html
  /cardrush     -> cardrush_force_of_will.html
  /serra        -> serra_force_of_will.html
  /blackfrog    -> blackfrog_force_of_will.html (EUC-JP bytes, served raw)
  /mintmall     -> mintmall_force_of_will.html
  /enndalgames  -> enndalgames_force_of_will.html
"""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

FIXTURES = Path(__file__).resolve().parent.parent / "tests" / "fixtures"


def _html(name: str) -> tuple[bytes, str]:
    return (FIXTURES / name).read_bytes(), "text/html; charset=utf-8"


def _json(name: str) -> tuple[bytes, str]:
    return (FIXTURES / name).read_bytes(), "application/json"


def _raw(name: str) -> tuple[bytes, str]:
    # No charset header → client must decode (BLACK FROG is EUC-JP).
    return (FIXTURES / name).read_bytes(), "text/html"


PAYLOADS: dict[str, tuple[bytes, str]] = {
    "/hareruya":    _html("hareruya_force_of_will_lazy.html"),
    "/scryfall":    _json("scryfall_force_of_will.json"),
    "/singlestar":  _html("singlestar_force_of_will.html"),
    "/tokyomtg":    _html("tokyomtg_force_of_will.html"),
    "/cardrush":    _html("cardrush_force_of_will.html"),
    "/serra":       _html("serra_force_of_will.html"),
    "/blackfrog":   _raw("blackfrog_force_of_will.html"),
    "/mintmall":    _html("mintmall_force_of_will.html"),
    "/enndalgames": _html("enndalgames_force_of_will.html"),
}


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        path = self.path.split("?", 1)[0]
        match = PAYLOADS.get(path)
        if match is None:
            self.send_response(404)
            self.end_headers()
            return
        body, ctype = match
        self.send_response(200)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        pass  # silent


def main():
    server = ThreadingHTTPServer(("127.0.0.1", 9001), Handler)
    print("mock shops listening on http://127.0.0.1:9001")
    server.serve_forever()


if __name__ == "__main__":
    main()
