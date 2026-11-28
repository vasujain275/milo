"""Focused end-to-end self-check for the local HTTPS OAuth fixture."""

import base64
import hashlib
import json
import ssl
import tempfile
import threading
import unittest
from http.server import ThreadingHTTPServer
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import parse_qs, urlencode, urlsplit
from urllib.request import HTTPRedirectHandler, HTTPSHandler, Request, build_opener

import simulator


class SimulatorSelfCheck(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory(prefix="simkl-selfcheck-")
        cert, key = simulator.generate_certificate(Path(cls.temp.name))
        cls.state = simulator.FixtureState(
            "selfcheck-client", "selfcheck-secret",
            "https://milo.test/api/v1/auth/simkl/callback", 123456, "free", "success",
        )
        cls.server = ThreadingHTTPServer(("127.0.0.1", 0), simulator.make_handler(cls.state))
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.load_cert_chain(cert, key)
        cls.server.socket = tls.wrap_socket(cls.server.socket, server_side=True)
        cls.thread = threading.Thread(target=cls.server.serve_forever, daemon=True)
        cls.thread.start()
        cls.origin = f"https://127.0.0.1:{cls.server.server_port}"
        cls.client_tls = ssl.create_default_context(cafile=str(cert))
        class NoRedirect(HTTPRedirectHandler):
            def redirect_request(self, _req, _fp, _code, _msg, _headers, _url):
                return None
        cls.opener = build_opener(NoRedirect(), HTTPSHandler(context=cls.client_tls))

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()
        cls.thread.join(timeout=2)
        cls.temp.cleanup()

    @classmethod
    def call(cls, path, data=None, headers=None):
        body = None if data is None else urlencode(data).encode()
        request = Request(cls.origin + path, data=body, headers=headers or {})
        try:
            with cls.opener.open(request) as response:
                return response.status, response.headers, response.read()
        except HTTPError as error:
            return error.code, error.headers, error.read()

    def test_pkce_identity_refresh_replay_revoke_and_controls(self):
        verifier = "fixture-verifier-that-is-long-enough-for-pkce"
        challenge = base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).rstrip(b"=").decode()
        status, headers, _ = self.call(
            "/oauth/authorize?" + urlencode({
                "client_id": "selfcheck-client",
                "redirect_uri": self.state.redirect_uri,
                "response_type": "code",
                "scope": "media:read media:write",
                "state": "selfcheck-state",
                "code_challenge": challenge,
                "code_challenge_method": "S256",
            })
        )
        self.assertEqual(status, 302)
        callback = parse_qs(urlsplit(headers["Location"]).query)
        self.assertEqual(callback["state"], ["selfcheck-state"])
        self.assertEqual(callback["iss"], ["https://simkl.com"])
        code = callback["code"][0]

        exchange = {
            "grant_type": "authorization_code", "client_id": "selfcheck-client",
            "client_secret": "selfcheck-secret", "code": code,
            "redirect_uri": self.state.redirect_uri, "code_verifier": verifier,
        }
        status, _, body = self.call("/oauth/token", exchange)
        self.assertEqual(status, 200)
        tokens = json.loads(body)
        self.assertEqual(tokens["scope"], "media:read media:write")
        status, _, body = self.call("/users/settings", headers={"Authorization": "Bearer " + tokens["access_token"]})
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["account"], {"id": 123456, "type": "free"})

        status, _, _ = self.call("/oauth/token", exchange)
        self.assertEqual(status, 400, "authorization code must be single-use")
        status, _, body = self.call("/oauth/token", {
            "grant_type": "refresh_token", "redirect_uri": self.state.redirect_uri,
            "refresh_token": tokens["refresh_token"],
        }, headers={"Authorization": "Basic " + base64.b64encode(b"selfcheck-client:selfcheck-secret").decode()})
        self.assertEqual(status, 200)
        refreshed = json.loads(body)
        self.assertEqual(refreshed["refresh_token"], tokens["refresh_token"])

        status, _, _ = self.call("/oauth/revoke", {
            "client_id": "selfcheck-client", "client_secret": "selfcheck-secret",
            "token": refreshed["access_token"],
        })
        self.assertEqual(status, 200)
        status, _, _ = self.call("/users/settings", headers={"Authorization": "Bearer " + refreshed["access_token"]})
        self.assertEqual(status, 401)

        status, _, body = self.call("/__control", {"mode": "bad-identity"})
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["mode"], "bad-identity")
        self.assertEqual(self.state.snapshot()[0], "bad-identity")


if __name__ == "__main__":
    unittest.main()
