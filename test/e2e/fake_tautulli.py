#!/usr/bin/env python3
"""Minimal fake Tautulli API for the end-to-end test of the exporter image.

Serves a fixed get_activity response on /api/v2, and an API error when the
apikey or cmd is wrong, so the test also checks the exporter's query string.

Usage: fake_tautulli.py <port> <apikey>
"""

import json
import sys
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import parse_qs, urlparse

ACTIVITY = {
    "stream_count": "3",
    "stream_count_transcode": 1,
    "stream_count_direct_play": 1,
    "stream_count_direct_stream": 1,
    "total_bandwidth": 12000,
    "lan_bandwidth": 2000,
    "wan_bandwidth": 10000,
    "sessions": [
        {
            "session_key": "101",
            "user": "alice",
            "player": "Living Room TV",
            "product": "Plex for Android (TV)",
            "platform": "Android",
            "transcode_decision": "transcode",
            "state": "playing",
            "location": "wan",
            "media_type": "episode",
            "grandparent_title": "Some Show",
            "title": "Pilot",
            "bandwidth": 8000,
            "ip_address": "203.0.113.10",
        },
        {
            "session_key": 102,
            "user": "bob",
            "player": "Chrome",
            "product": "Plex Web",
            "platform": "Chrome",
            "transcode_decision": "direct play",
            "state": "paused",
            "location": "lan",
            "media_type": "movie",
            "full_title": "A Movie",
            "bandwidth": "2000.5",
            "ip_address": "192.168.1.20",
        },
        {
            "session_key": 103,
            "user": "carol",
            "player": "iPhone",
            "product": "Plex for iOS",
            "platform": "iOS",
            "transcode_decision": "copy",
            "state": "buffering",
            "location": "wan",
            "media_type": "track",
            "title": "A Song",
            "bandwidth": 1999.5,
            "ip_address": "198.51.100.7",
        },
    ],
}


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):  # noqa: N802 (http.server naming)
        url = urlparse(self.path)
        query = parse_qs(url.query)
        if url.path != "/api/v2":
            self.send_error(404)
            return
        if query.get("apikey") != [API_KEY] or query.get("cmd") != ["get_activity"]:
            body = {"response": {"result": "error", "message": "Invalid apikey or cmd", "data": {}}}
        else:
            body = {"response": {"result": "success", "message": None, "data": ACTIVITY}}
        payload = json.dumps(body).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, fmt, *args):
        sys.stderr.write("fake-tautulli: " + (fmt % args) + "\n")


if __name__ == "__main__":
    PORT = int(sys.argv[1])
    API_KEY = sys.argv[2]
    HTTPServer(("127.0.0.1", PORT), Handler).serve_forever()
