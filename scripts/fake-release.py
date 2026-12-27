"""Serves a folder the way GitHub serves releases, to test "falcon update".

usage: fake-release.py PORT VERSION FOLDER
"""
import functools
import http.server
import sys

port, version, folder = int(sys.argv[1]), sys.argv[2], sys.argv[3]


class Handler(http.server.SimpleHTTPRequestHandler):
    def do_GET(self):
        head, _, name = self.path.rpartition("/")
        if head == "/latest/download":
            self.send_response(302)
            self.send_header("Location", f"/download/v{version}/{name}")
            self.end_headers()
            return
        self.path = "/" + name
        super().do_GET()


http.server.HTTPServer(("127.0.0.1", port), functools.partial(Handler, directory=folder)).serve_forever()
