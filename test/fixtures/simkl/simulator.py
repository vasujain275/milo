#!/usr/bin/env python3
"""Local HTTPS SIMKL OAuth fixture. Never use this server for real accounts."""

from __future__ import annotations

import argparse
import base64
import hashlib
import json
import secrets
import ssl
import subprocess
import tempfile
import threading
from dataclasses import dataclass
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlencode, urlsplit, urlunsplit


MODES = {
    "success",
    "token-error",
    "wrong-scope",
    "bad-identity",
    "revoked",
    "callback-state-mismatch",
    "callback-issuer-mismatch",
    "callback-error",
}
REQUIRED_SCOPE = "media:read media:write"


@dataclass(frozen=True)
class Identity:
    account_id: int
    account_type: str


@dataclass(frozen=True)
class Grant:
    challenge: str
    identity: Identity
    mode: str


@dataclass
class Token:
    identity: Identity
    mode: str
    revoked: bool = False


class FixtureState:
    def __init__(self, client_id: str, client_secret: str, redirect_uri: str,
                 account_id: int, account_type: str, mode: str) -> None:
        self.client_id = client_id
        self.client_secret = client_secret
        self.redirect_uri = redirect_uri
        self.account_id = account_id
        self.account_type = account_type
        self.mode = mode
        self.lock = threading.Lock()
        self.codes: dict[str, Grant] = {}
        self.access_tokens: dict[str, Token] = {}
        self.refresh_tokens: dict[str, tuple[Identity, str]] = {}
        self.libraries: dict[int, list[dict]] = {}

    def snapshot(self) -> tuple:
        with self.lock:
            return (self.mode, self.account_id, self.account_type)


def _b64url(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode("ascii")


def make_handler(state: FixtureState):
    class Handler(BaseHTTPRequestHandler):
        server_version = "MiloSIMKLFixture/1"
        sys_version = ""

        def log_message(self, _format: str, *_args) -> None:
            # OAuth codes and tokens must never enter access logs.
            return

        def _json(self, status: int, value: dict) -> None:
            body = json.dumps(value, separators=(",", ":")).encode()
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Cache-Control", "no-store")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def _body(self) -> bytes:
            length = int(self.headers.get("Content-Length", "0"))
            if length < 0 or length > 16384:
                raise ValueError("request body too large")
            return self.rfile.read(length)

        def _form(self) -> dict[str, str]:
            values = parse_qs(self._body().decode("utf-8"), keep_blank_values=True)
            return {key: value[0] for key, value in values.items()}

        def _valid_client(self, form: dict[str, str]) -> bool:
            client_id = form.get("client_id", "")
            client_secret = form.get("client_secret", "")
            authorization = self.headers.get("Authorization", "")
            if authorization.startswith("Basic "):
                try:
                    raw = base64.b64decode(authorization[6:], validate=True).decode("utf-8")
                    client_id, separator, client_secret = raw.partition(":")
                    if not separator:
                        return False
                except (ValueError, UnicodeDecodeError):
                    return False
            return client_id == state.client_id and client_secret == state.client_secret

        def do_GET(self) -> None:
            parsed = urlsplit(self.path)
            if parsed.path == "/__health":
                self._json(200, {"ok": True})
                return
            if parsed.path == "/oauth/authorize":
                self._authorize(parse_qs(parsed.query))
                return
            if parsed.path == "/users/settings":
                self._settings()
                return
            if parsed.path.startswith("/__library/"):
                self._library(parsed.path.removeprefix("/__library/"))
                return
            self._json(404, {"error": "not_found"})

        def _authorize(self, query: dict[str, list[str]]) -> None:
            def one(key: str) -> str:
                values = query.get(key, [])
                return values[0] if len(values) == 1 else ""

            redirect_uri = one("redirect_uri")
            challenge = one("code_challenge")
            mode, account_id, account_type = state.snapshot()
            if one("client_id") != state.client_id or redirect_uri != state.redirect_uri:
                self._json(400, {"error": "invalid_client_or_redirect"})
                return
            if one("response_type") != "code" or one("code_challenge_method") != "S256":
                self._json(400, {"error": "pkce_required"})
                return
            if one("scope") != REQUIRED_SCOPE or not one("state") or len(challenge) != 43:
                self._json(400, {"error": "invalid_authorization_request"})
                return

            callback = dict(parse_qs(urlsplit(redirect_uri).query, keep_blank_values=True))
            state_value = one("state")
            issuer = "https://simkl.com"
            if mode == "callback-state-mismatch":
                state_value = "fixture-wrong-state"
            elif mode == "callback-issuer-mismatch":
                issuer = "https://attacker.invalid"
            elif mode == "callback-error":
                callback.update({"error": ["access_denied"]})
            else:
                code = secrets.token_urlsafe(32)
                selected_id = one("fixture_account_id")
                selected_type = one("fixture_account_type") or account_type
                if selected_id:
                    try:
                        account_id = int(selected_id)
                    except ValueError:
                        self._json(400, {"error": "invalid_fixture_account"})
                        return
                if account_id <= 0 or selected_type not in {"free", "pro", "vip"}:
                    self._json(400, {"error": "invalid_fixture_account"})
                    return
                with state.lock:
                    state.codes[code] = Grant(challenge, Identity(account_id, selected_type), mode)
                callback.update({"code": [code]})
            callback.update({"state": [state_value], "iss": [issuer]})
            target = urlunsplit((urlsplit(redirect_uri)._replace(query=urlencode(callback, doseq=True))))
            self.send_response(302)
            self.send_header("Location", target)
            self.send_header("Cache-Control", "no-store")
            self.send_header("Content-Length", "0")
            self.end_headers()

        def do_POST(self) -> None:
            parsed = urlsplit(self.path)
            if parsed.path == "/oauth/token":
                self._token(self._form())
            elif parsed.path == "/oauth/revoke":
                self._revoke(self._form())
            elif parsed.path == "/__control":
                self._control()
            else:
                self._json(404, {"error": "not_found"})

        def _token(self, form: dict[str, str]) -> None:
            mode, _account_id, _account_type = state.snapshot()
            if mode == "token-error":
                self._json(503, {"error": "temporarily_unavailable"})
                return
            if not self._valid_client(form):
                self._json(401, {"error": "invalid_client"})
                return
            if form.get("redirect_uri") != state.redirect_uri:
                self._json(400, {"error": "redirect_uri_mismatch"})
                return
            grant_type = form.get("grant_type")
            if grant_type == "authorization_code":
                code = form.get("code", "")
                verifier = form.get("code_verifier", "")
                challenge = _b64url(hashlib.sha256(verifier.encode()).digest())
                with state.lock:
                    grant = state.codes.pop(code, None)
                if not grant or not secrets.compare_digest(grant.challenge, challenge):
                    self._json(400, {"error": "invalid_grant"})
                    return
                identity, mode = grant.identity, grant.mode
                refresh = secrets.token_urlsafe(32)
                with state.lock:
                    state.refresh_tokens[refresh] = (identity, mode)
            elif grant_type == "refresh_token":
                refresh = form.get("refresh_token", "")
                with state.lock:
                    grant = state.refresh_tokens.get(refresh)
                    if not grant:
                        self._json(400, {"error": "invalid_grant"})
                        return
                    identity, mode = grant
            else:
                self._json(400, {"error": "unsupported_grant_type"})
                return
            access = secrets.token_urlsafe(32)
            with state.lock:
                state.access_tokens[access] = Token(identity, mode)
            scope = "media:read" if mode == "wrong-scope" else REQUIRED_SCOPE
            self._json(200, {
                "access_token": access,
                "token_type": "bearer",
                "expires_in": 604800,
                "refresh_token": refresh,
                "scope": scope,
            })

        def _settings(self) -> None:
            authorization = self.headers.get("Authorization", "")
            token = authorization.removeprefix("Bearer ") if authorization.startswith("Bearer ") else ""
            _mode, _account_id, _account_type = state.snapshot()
            with state.lock:
                access = state.access_tokens.get(token)
            if access is None or access.revoked or access.mode == "revoked":
                self._json(401, {"error": "invalid_token"})
                return
            identity = access.identity
            if access.mode == "bad-identity":
                self._json(200, {"account": {"type": identity.account_type}})
                return
            self._json(200, {
                "user": {"name": "fixture-user"},
                "account": {"id": identity.account_id, "type": identity.account_type},
            })

        def _library(self, raw_account_id: str) -> None:
            if not self.client_address[0].startswith("127."):
                self._json(403, {"error": "loopback_only"})
                return
            try:
                account_id = int(raw_account_id)
                if account_id <= 0:
                    raise ValueError
                with state.lock:
                    library = state.libraries.setdefault(account_id, [])
                self._json(200, {"account_id": account_id, "items": library})
            except ValueError:
                self._json(400, {"error": "invalid_account_id"})

        def _revoke(self, form: dict[str, str]) -> None:
            if not self._valid_client(form):
                self._json(401, {"error": "invalid_client"})
                return
            token = form.get("token", "")
            with state.lock:
                if token in state.access_tokens:
                    state.access_tokens[token].revoked = True
                state.refresh_tokens.pop(token, None)
            self._json(200, {})

        def _control(self) -> None:
            if not self.client_address[0].startswith("127."):
                self._json(403, {"error": "loopback_only"})
                return
            try:
                content_type = self.headers.get("Content-Type", "")
                if content_type.startswith("application/json"):
                    body = json.loads(self._body() or b"{}")
                    if not isinstance(body, dict):
                        raise ValueError("control body must be an object")
                else:
                    body = {k: v[0] for k, v in parse_qs(
                        self._body().decode("utf-8"), keep_blank_values=True
                    ).items()}
                query = parse_qs(urlsplit(self.path).query)
                mode = query.get("mode", [body.get("mode", "")])[0]
                account_id = query.get("account_id", [body.get("account_id", "")])[0]
                account_type = query.get("account_type", [body.get("account_type", "")])[0]
                library = body.get("library")
                library_account_id = body.get("library_account_id", account_id)
                if mode and mode not in MODES:
                    self._json(400, {"error": "invalid_mode"})
                    return
                with state.lock:
                    if mode:
                        state.mode = mode
                    if account_id:
                        state.account_id = int(account_id)
                    if account_type in {"free", "pro", "vip"}:
                        state.account_type = account_type
                    if library is not None:
                        if not isinstance(library, list) or not all(isinstance(item, dict) for item in library):
                            raise ValueError("library must be a list of objects")
                        key = int(library_account_id or state.account_id)
                        if key <= 0:
                            raise ValueError("invalid library account")
                        state.libraries[key] = library
                self._json(200, {"mode": state.mode, "account_id": state.account_id})
            except (ValueError, TypeError):
                self._json(400, {"error": "invalid_control"})

    return Handler


def generate_certificate(directory: Path) -> tuple[Path, Path]:
    cert = directory / "fixture-ca.pem"
    key = directory / "fixture-key.pem"
    subprocess.run([
        "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
        "-keyout", str(key), "-out", str(cert), "-subj", "/CN=Milo SIMKL fixture",
        "-addext", "subjectAltName=DNS:localhost,IP:127.0.0.1,IP:10.0.2.2",
        "-addext", "basicConstraints=critical,CA:TRUE",
        "-addext", "keyUsage=critical,digitalSignature,keyEncipherment,keyCertSign",
    ], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    return cert, key


def serve(args: argparse.Namespace) -> None:
    temp = None
    if args.cert and args.key:
        cert, key = Path(args.cert), Path(args.key)
    else:
        temp = tempfile.TemporaryDirectory(prefix="milo-simkl-fixture-")
        cert, key = generate_certificate(Path(temp.name))
    state = FixtureState(args.client_id, args.client_secret, args.redirect_uri,
                         args.account_id, args.account_type, args.mode)
    server = ThreadingHTTPServer((args.host, args.port), make_handler(state))
    server.daemon_threads = True
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.minimum_version = ssl.TLSVersion.TLSv1_2
    context.load_cert_chain(certfile=cert, keyfile=key)
    server.socket = context.wrap_socket(server.socket, server_side=True)
    print(f"SIMKL fixture: https://127.0.0.1:{args.port}", flush=True)
    print(f"Android emulator origin: https://10.0.2.2:{args.port}", flush=True)
    print(f"CA certificate: {cert}", flush=True)
    print(f"Client ID: {args.client_id}", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
        if temp:
            temp.cleanup()


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=8443)
    parser.add_argument("--redirect-uri", required=True, help="Exact HTTPS callback registered in the API fixture")
    parser.add_argument("--client-id", default="milo-fixture-client")
    parser.add_argument("--client-secret", default="milo-fixture-secret")
    parser.add_argument("--account-id", type=int, default=123456)
    parser.add_argument("--account-type", choices=("free", "pro", "vip"), default="free")
    parser.add_argument("--mode", choices=sorted(MODES), default="success")
    parser.add_argument("--cert", help="Use an externally generated ephemeral certificate")
    parser.add_argument("--key", help="Use the matching private key")
    args = parser.parse_args()
    if bool(args.cert) != bool(args.key):
        parser.error("--cert and --key must be provided together")
    if not args.redirect_uri.startswith("https://"):
        parser.error("--redirect-uri must use HTTPS")
    serve(args)


if __name__ == "__main__":
    main()
