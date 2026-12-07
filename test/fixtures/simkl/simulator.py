#!/usr/bin/env python3
"""Local HTTPS SIMKL OAuth fixture. Never use this server for real accounts."""

from __future__ import annotations

import argparse
import base64
import hashlib
import json
import secrets
import socket
import ssl
import subprocess
import tempfile
import threading
import time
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
MEDIA_TYPES = {"shows", "movies", "anime"}
CATALOG = [
    {"title": "Fixture Catalog Collision", "year": 2024, "endpoint_type": "movies", "poster": "https://simkl.test/poster/9111", "url": "https://simkl.test/movies/9111", "ids": {"simkl_id": 9111, "slug": "fixture-catalog-collision-movie"}, "details": {"overview": "A detective returns to the city where a vanished film was last seen.", "genres": ["Mystery", "Drama"], "runtime": 112, "ratings": {"simkl": {"rating": 8.1}}, "total_episodes": 1, "ids": {"simkl": 9111, "slug": "fixture-catalog-collision-movie"}}},
    {"title": "Fixture Quick Mystery", "year": 2025, "endpoint_type": "movies", "poster": None, "url": "https://simkl.test/movies/9113/fixture-quick-mystery", "ids": {"simkl_id": 9113, "slug": "fixture-quick-mystery"}, "details": {"overview": "A compact mystery unfolds over one evening.", "genres": ["Mystery", "Drama"], "runtime": 82, "total_episodes": 1, "ids": {"simkl": 9113, "slug": "fixture-quick-mystery"}}},
    {"title": "Fixture Catalog Collision", "year": 2023, "endpoint_type": "tv", "poster": "https://simkl.test/poster/9111", "url": "https://simkl.test/tv/9111", "ids": {"simkl_id": 9111, "slug": "fixture-catalog-collision-tv"}, "details": {"ids": {"simkl": 9111, "slug": "fixture-catalog-collision-tv"}}},
    {"title": "Fixture Catalog Collision", "year": 2022, "endpoint_type": "anime", "poster": "https://simkl.test/poster/9111", "url": "https://simkl.test/anime/9111", "ids": {"simkl_id": 9111, "slug": "fixture-catalog-collision-anime"}, "details": {"ids": {"simkl": 9111, "slug": "fixture-catalog-collision-anime"}}},
    {"title": "Fixture Airing Coercion", "year": 2025, "endpoint_type": "tv", "poster": "https://simkl.test/poster/9112", "url": "https://simkl.test/tv/9112", "ids": {"simkl_id": 9112, "slug": "fixture-airing-coercion"}, "details": {"ids": {"simkl": 9112, "slug": "fixture-airing-coercion"}}},
    {"title": "Slice Sixteen Fixture Show", "year": 2026, "endpoint_type": "tv", "poster": None, "url": "https://simkl.test/tv/9160/slice-sixteen-fixture-show", "ids": {"simkl_id": 9160, "slug": "slice-sixteen-fixture-show"}, "details": {"ids": {"simkl": 9160, "slug": "slice-sixteen-fixture-show"}}},
]
TRENDING_LAST_MODIFIED = "Mon, 30 Nov 2026 00:00:00 GMT"


def _trending_feed() -> dict:
    sections = {"tv": [], "anime": [], "movies": []}
    for section, endpoint, catalog_kind in (("tv", "tv", "tv"), ("anime", "anime", "anime"), ("movies", "movies", "movies")):
        title_kind = "Movie" if section == "movies" else ("Anime" if section == "anime" else "TV")
        target = next(row for row in CATALOG if row["endpoint_type"] == catalog_kind and row["ids"]["simkl_id"] == 9111)
        sections[section].append({
            "title": target["title"], "year": target["year"],
            "url": f"/{endpoint}/9111/{target['ids']['slug']}", "ids": {"simkl_id": 9111},
        })
        if section == "movies":
            sections[section][0]["runtime"] = f'{target["details"]["runtime"]}m'
            sections[section][0]["genres"] = target["details"]["genres"]
            short = next(row for row in CATALOG if row["ids"]["simkl_id"] == 9113)
            sections[section].append({
                "title": short["title"], "year": short["year"],
                "url": "/movies/9113/fixture-quick-mystery", "ids": {"simkl_id": 9113},
                "runtime": f'{short["details"]["runtime"]}m', "genres": short["details"]["genres"],
            })
        if section == "tv":
            row = next(row for row in CATALOG if row["ids"]["simkl_id"] == 9160)
            sections[section].append({
                "title": row["title"], "year": row["year"],
                "url": f"/tv/9160/{row['ids']['slug']}", "ids": {"simkl_id": 9160},
            })
        for index in range(1, 99 if section in {"tv", "movies"} else 100):
            simkl_id = 12000 + (0 if section == "movies" else 100 if section == "tv" else 200) + index
            sections[section].append({
                "title": f"Fixture Trending {title_kind} {index}", "year": 2020 + index % 7,
                "url": f"/{endpoint}/{simkl_id}/fixture-trending-{index}",
                "ids": {"simkl_id": simkl_id},
            })
    return sections


TRENDING_FEED = _trending_feed()


def _default_activities() -> dict:
    stamp = "2026-01-01T00:00:00Z"
    return {
        "all": stamp,
        "tv_shows": {"all": stamp, "watching": stamp, "completed": stamp, "plantowatch": stamp, "removed_from_list": stamp},
        "movies": {"all": stamp, "completed": stamp, "plantowatch": stamp, "removed_from_list": stamp},
        "anime": {"all": stamp, "watching": stamp, "completed": stamp, "plantowatch": stamp, "removed_from_list": stamp},
    }


def _ids(media_type: str, row: dict) -> dict:
    item = row.get("movie" if media_type == "movies" else "show", {})
    return item.get("ids", {})


def _simkl_ids_only(media_type: str, row: dict) -> dict:
    return {"movie" if media_type == "movies" else "show": {"ids": _ids(media_type, row)}}


def _public_row(row: dict, include_next_watch_info: bool = False) -> dict:
    return {
        key: value for key, value in row.items()
        if not key.startswith("_") and (
            key != "next_to_watch_info"
            or (include_next_watch_info and row.get("status") == "watching" and value is not None)
        )
    }


def _apply_race_change(state: "FixtureState", account_id: int, change: dict) -> None:
    media_type = change.get("media_type")
    item = change.get("item")
    if media_type not in MEDIA_TYPES or not isinstance(item, dict):
        return
    with state.lock:
        rows = state.media_libraries.setdefault(account_id, {}).setdefault(media_type, [])
        item_id = _ids(media_type, item).get("simkl")
        rows[:] = [row for row in rows if _ids(media_type, row).get("simkl") != item_id]
        rows.append(item)
        if "activities" in change and isinstance(change["activities"], dict):
            state.activities[account_id] = change["activities"]
        elif item.get("_updated_at"):
            stamp = item["_updated_at"]
            category = "tv_shows" if media_type == "shows" else media_type
            activities = state.activities.setdefault(account_id, _default_activities())
            activities["all"] = stamp
            activities.setdefault(category, {})[item.get("status", "all")] = stamp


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
        self.media_libraries: dict[int, dict[str, list[dict]]] = {}
        self.activities: dict[int, dict] = {}
        self.watched_history: dict[int, dict[tuple, dict]] = {}
        self.request_counts: dict[int, dict[str, int]] = {}
        self.status_writes: dict[int, list[dict]] = {}
        self.catalog_rate_limit_next: dict[tuple[int, str], int] = {}
        self.add_to_list_ambiguous_next: dict[int, int] = {}
        self.add_to_list_lost_response_next: dict[int, int] = {}
        self.trending_unavailable_next = 0
        self.trending_malformed_next = 0
        self.trending_oversize_next = 0
        self.model_request_count = 0
        self.model_delay_next_ms = 0
        self.model_malformed_next = 0
        self.rate_limit_next: dict[int, int] = {}
        self.fail_next: dict[tuple[int, str], int] = {}
        self.delay_next_ms: dict[tuple[int, str], int] = {}
        self.race_after: dict[tuple[int, str], dict] = {}
        self.history_fail_next: dict[int, int] = {}
        self.history_reject_next: dict[int, int] = {}
        self.history_lost_response_next: dict[int, int] = {}
        self.history_delay_next_ms: dict[int, int] = {}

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

        def _json(self, status: int, value, headers: dict[str, str] | None = None) -> None:
            body = json.dumps(value, separators=(",", ":")).encode()
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Cache-Control", "no-store")
            for key, header_value in (headers or {}).items():
                self.send_header(key, header_value)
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
            if parsed.path == "/__control/stats":
                self._stats(parse_qs(parsed.query))
                return
            if parsed.path == "/discover/trending/today_100.json":
                self._trending()
                return
            if parsed.path == "/v1/chat/completions":
                self._json(405, {"error": "method_not_allowed"})
                return
            if parsed.path == "/sync/activities":
                self._sync("activities", "", parse_qs(parsed.query))
                return
            if parsed.path.startswith("/search/"):
                self._search(parsed.path.removeprefix("/search/"), parse_qs(parsed.query))
                return
            if parsed.path.startswith(("/movies/", "/tv/", "/anime/")):
                self._details(parsed.path)
                return
            if parsed.path.startswith("/sync/all-items/"):
                media_path = parsed.path.removeprefix("/sync/all-items/")
                media_type = media_path.removesuffix("/all")
                self._sync("all-items", media_type, parse_qs(parsed.query))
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
            elif parsed.path == "/sync/history":
                self._history_write()
            elif parsed.path == "/sync/add-to-list":
                self._add_to_list()
            elif parsed.path == "/v1/chat/completions":
                self._model_chat_completion()
            else:
                self._json(404, {"error": "not_found"})

        def _model_chat_completion(self) -> None:
            # This local endpoint implements only the bounded Chat Completions
            # shape used by the test model adapter. It never stores prompt text,
            # generated replies, or authorization headers.
            if not self.headers.get("Authorization", "").startswith("Bearer "):
                self._json(401, {"error": "invalid_api_key"})
                return
            try:
                payload = json.loads(self._body() or b"{}")
                if (not isinstance(payload, dict) or payload.get("stream") is not False
                        or not isinstance(payload.get("model"), str)
                        or not isinstance(payload.get("messages"), list)):
                    raise ValueError("invalid chat completion request")
                messages = payload["messages"]
                if not messages or any(not isinstance(row, dict) for row in messages):
                    raise ValueError("invalid chat completion messages")
            except (ValueError, TypeError, json.JSONDecodeError):
                self._json(400, {"error": "invalid_request"})
                return

            with state.lock:
                state.model_request_count += 1
                delay_ms = state.model_delay_next_ms
                state.model_delay_next_ms = 0
                malformed = state.model_malformed_next
                if malformed:
                    state.model_malformed_next -= 1
            if delay_ms:
                time.sleep(delay_ms / 1000)
            if malformed:
                malformed_body = b'{"choices":'
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Cache-Control", "no-store")
                self.send_header("Content-Length", str(len(malformed_body)))
                self.end_headers()
                self.wfile.write(malformed_body)
                return

            prompt = {}
            for message in reversed(messages):
                if message.get("role") == "user" and isinstance(message.get("content"), str):
                    try:
                        candidate = json.loads(message["content"])
                        if isinstance(candidate, dict):
                            prompt = candidate
                    except json.JSONDecodeError:
                        pass
                    break
            text = prompt.get("text", "")
            tonight_candidates = prompt.get("candidates")
            tonight_candidate = next((candidate for candidate in tonight_candidates or []
                                      if isinstance(candidate, dict)
                                      and isinstance(candidate.get("key"), str)
                                      and isinstance(candidate.get("facts"), list)
                                      and candidate["facts"]
                                      and isinstance(candidate["facts"][0], dict)
                                      and isinstance(candidate["facts"][0].get("id"), str)), None) \
                if isinstance(tonight_candidates, list) else None
            if tonight_candidate is not None:
                # The fixture chooses only opaque IDs supplied by Go. It never
                # receives or returns title text for this bounded selector.
                content = json.dumps({
                    "candidate_key": tonight_candidate["key"],
                    "evidence_ids": [tonight_candidate["facts"][0]["id"]],
                }, separators=(",", ":"))
                self._json(200, {
                    "id": "chatcmpl-fixture-tonight",
                    "object": "chat.completion",
                    "choices": [{"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": content}}],
                })
                return
            if text == "Give me a short sci-fi show":
                reply = "Start with the fixture sci-fi series."
                reason = "A show from the current SIMKL fixture candidates."
            elif text == "Something lighter":
                reply = "Try this lighter pick from the SIMKL chart."
                reason = "A lighter show from the current SIMKL fixture candidates."
            else:
                reply = "Here is a grounded fixture response."
                reason = "This title is among the current SIMKL fixture candidates."
            key = ""
            proposal = None
            candidates = prompt.get("candidates", [])
            if isinstance(candidates, list):
                for candidate in candidates:
                    if not isinstance(candidate, dict):
                        continue
                    if (not key and candidate.get("type") == "show"
                            and candidate.get("title") == "Fixture Catalog Collision"
                            and isinstance(candidate.get("key"), str)):
                        key = candidate["key"]
                    offer = candidate.get("offer")
                    if (proposal is None and isinstance(offer, dict)
                            and offer.get("action") in {"watchlist", "episode_watched"}
                            and isinstance(candidate.get("key"), str)):
                        proposal = {"key": candidate["key"]}
            recommendations = [{"key": key, "reason": reason}] if key else []
            result = {"reply": reply, "recommendations": recommendations}
            if proposal is not None:
                result["proposal"] = proposal
            content = json.dumps(result, separators=(",", ":"))
            self._json(200, {
                "id": "chatcmpl-fixture",
                "object": "chat.completion",
                "choices": [{"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": content}}],
            })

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

        def _stats(self, query: dict[str, list[str]]) -> None:
            if not self.client_address[0].startswith("127."):
                self._json(403, {"error": "loopback_only"})
                return
            try:
                account_id = int(query.get("account_id", [""])[0])
            except ValueError:
                self._json(400, {"error": "invalid_account_id"})
                return
            with state.lock:
                counts = dict(state.request_counts.get(account_id, {}))
                history = [dict(record) for record in state.watched_history.get(account_id, {}).values()]
                status_writes = [dict(record) for record in state.status_writes.get(account_id, [])]
                model_requests = state.model_request_count
            self._json(200, {"account_id": account_id, "requests": counts, "history": history, "status_writes": status_writes, "model_requests": model_requests})

        def _catalog_account(self, endpoint: str, route_key: str, needs_auth: bool):
            if self.headers.get("simkl-api-key") != state.client_id:
                self._json(401, {"error": "invalid_api_key"})
                return None
            token = self.headers.get("Authorization", "").removeprefix("Bearer ")
            with state.lock:
                access = state.access_tokens.get(token)
                if needs_auth and (access is None or access.revoked or access.mode == "revoked"):
                    self._json(401, {"error": "invalid_token"})
                    return None
                account_id = access.identity.account_id if access else state.account_id
                counts = state.request_counts.setdefault(account_id, {})
                counts[route_key] = counts.get(route_key, 0) + 1
                limited = state.catalog_rate_limit_next.get((account_id, route_key), 0)
                if limited:
                    state.catalog_rate_limit_next[(account_id, route_key)] = limited - 1
            if limited:
                self.send_response(429)
                self.send_header("Retry-After", "2")
                self.send_header("Content-Type", "application/json")
                self.send_header("Cache-Control", "no-store")
                body = b'{"error":"rate_limited"}'
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return None
            return account_id

        def _search(self, search_type: str, query: dict[str, list[str]]) -> None:
            if search_type not in {"movie", "tv", "anime", "all"}:
                self._json(404, {"error": "not_found"})
                return
            account_id = self._catalog_account("search", f"search/{search_type}", True)
            if account_id is None:
                return
            text = query.get("q", [""])[0].strip().casefold()
            try:
                page = int(query.get("page", ["1"])[0])
                limit = int(query.get("limit", ["10"])[0])
            except ValueError:
                self._json(400, {"error": "invalid_search"})
                return
            if not text or page < 1 or limit < 1 or limit > 50:
                self._json(400, {"error": "invalid_search"})
                return
            kinds = {"movie": {"movies"}, "tv": {"tv"}, "anime": {"anime"}, "all": {"movies", "tv", "anime"}}[search_type]
            matches = [row for row in CATALOG if row["endpoint_type"] in kinds and text in row["title"].casefold()]
            offset = (page - 1) * limit
            result = [{key: value for key, value in row.items() if key != "details"} for row in matches[offset:offset + limit]]
            self._json(200, result, {
                "X-Pagination-Page": str(page),
                "X-Pagination-Limit": str(limit),
                "X-Pagination-Page-Count": str((len(matches) + limit - 1) // limit),
                "X-Pagination-Item-Count": str(len(matches)),
            })

        def _details(self, path: str) -> None:
            route_type, _, raw_id = path.strip("/").partition("/")
            route_key = f"{route_type}/{raw_id}"
            account_id = self._catalog_account("details", route_key, False)
            if account_id is None:
                return
            kind = {"movies": "movies", "tv": "tv", "anime": "anime"}.get(route_type)
            if not kind or not raw_id.isdigit():
                self._json(404, {"error": "not_found"})
                return
            item = next((row for row in CATALOG if row["endpoint_type"] == kind and row["ids"]["simkl_id"] == int(raw_id)), None)
            if item is None:
                self._json(404, {"error": "not_found"})
                return
            detail = {key: item[key] for key in ("title", "year", "poster", "url")}
            detail.update({key: value for key, value in item["details"].items() if key != "ids"})
            detail["ids"] = item["details"]["ids"]
            self._json(200, detail)

        def _trending(self) -> None:
            with state.lock:
                counts = state.request_counts.setdefault(state.account_id, {})
                key = "discover/trending/today_100"
                counts[key] = counts.get(key, 0) + 1
                unavailable = state.trending_unavailable_next
                malformed = state.trending_malformed_next
                oversize = state.trending_oversize_next
                if unavailable:
                    state.trending_unavailable_next -= 1
                elif malformed:
                    state.trending_malformed_next -= 1
                elif oversize:
                    state.trending_oversize_next -= 1
            if unavailable:
                self._json(503, {"error": "temporarily_unavailable"})
                return
            if self.headers.get("If-Modified-Since") == TRENDING_LAST_MODIFIED:
                self.send_response(304)
                self.send_header("Last-Modified", TRENDING_LAST_MODIFIED)
                self.send_header("Cache-Control", "public, max-age=0, must-revalidate")
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            if malformed:
                body = b'{"tv":'
            elif oversize:
                body = b'{"padding":"' + b"x" * (2 * 1024 * 1024) + b'"}'
            else:
                body = json.dumps(TRENDING_FEED, separators=(",", ":")).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Cache-Control", "public, max-age=0, must-revalidate")
            self.send_header("Last-Modified", TRENDING_LAST_MODIFIED)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def _sync(self, endpoint: str, media_type: str, query: dict[str, list[str]]) -> None:
            authorization = self.headers.get("Authorization", "")
            token = authorization.removeprefix("Bearer ") if authorization.startswith("Bearer ") else ""
            with state.lock:
                access = state.access_tokens.get(token)
                if access is None or access.revoked or access.mode == "revoked":
                    self._json(401, {"error": "invalid_token"})
                    return
                account_id = access.identity.account_id
                status = query.get("status", [""])[0]
                key = endpoint if not media_type else f"{endpoint}/{media_type}"
                if status:
                    key += f"?status={status}"
                counts = state.request_counts.setdefault(account_id, {})
                counts[key] = counts.get(key, 0) + 1
                limited = state.rate_limit_next.get(account_id, 0)
                failed_key = (account_id, key)
                failed = state.fail_next.get(failed_key, 0)
                delay_ms = state.delay_next_ms.pop(failed_key, 0)
                race_change = state.race_after.get(failed_key)
                if limited:
                    state.rate_limit_next[account_id] = limited - 1
                elif failed:
                    state.fail_next[failed_key] = failed - 1
                activities = state.activities.get(account_id)
                libraries = state.media_libraries.get(account_id, {})
            if limited:
                self.send_response(429)
                self.send_header("Retry-After", "2")
                self.send_header("Content-Type", "application/json")
                self.send_header("Cache-Control", "no-store")
                self.send_header("Content-Length", str(len(b'{"error":"rate_limited"}')))
                self.end_headers()
                self.wfile.write(b'{"error":"rate_limited"}')
                return
            if delay_ms:
                time.sleep(delay_ms / 1000)
            if failed:
                self._json(503, {"error": "temporarily_unavailable"})
                return
            if race_change:
                with state.lock:
                    race_change = state.race_after.pop(failed_key, None)
            if endpoint == "activities":
                self._json(200, activities or _default_activities())
                if race_change:
                    _apply_race_change(state, account_id, race_change)
                return
            if media_type not in MEDIA_TYPES:
                self._json(404, {"error": "not_found"})
                return
            params = {key: values[0] for key, values in query.items() if len(values) == 1}
            rows = libraries.get(media_type, [])
            if params.get("extended") == "simkl_ids_only":
                rows = [_simkl_ids_only(media_type, row) for row in rows]
            elif params.get("date_from"):
                rows = [row for row in rows if row.get("_updated_at", "") >= params["date_from"]]
            if params.get("status"):
                rows = [row for row in rows if row.get("status") == params["status"]]
            field = "shows" if media_type == "shows" else media_type
            include_next_watch_info = params.get("next_watch_info") == "yes"
            self._json(200, {field: [_public_row(row, include_next_watch_info) for row in rows]})
            if race_change:
                _apply_race_change(state, account_id, race_change)

        def _add_to_list(self) -> None:
            account_id = self._catalog_account("add-to-list", "add-to-list", True)
            if account_id is None:
                return
            try:
                body = json.loads(self._body() or b"{}")
                if not isinstance(body, dict) or len(body) != 1:
                    raise ValueError("expected one media category")
                media_type, rows = next(iter(body.items()))
                if media_type not in MEDIA_TYPES or not isinstance(rows, list) or len(rows) != 1:
                    raise ValueError("expected one typed item")
                item = rows[0]
                ids = item.get("ids") if isinstance(item, dict) else None
                simkl_id = ids.get("simkl") if isinstance(ids, dict) else None
                to = item.get("to") if isinstance(item, dict) else None
                if not isinstance(simkl_id, int) or isinstance(simkl_id, bool) or simkl_id <= 0 or to not in {"plantowatch", "watching", "completed", "hold", "dropped"}:
                    raise ValueError("invalid status item")
            except (ValueError, TypeError, json.JSONDecodeError):
                self._json(400, {"error": "invalid_parameter"})
                return
            with state.lock:
                ambiguous = state.add_to_list_ambiguous_next.get(account_id, 0)
                lost = state.add_to_list_lost_response_next.get(account_id, 0)
                if ambiguous:
                    state.add_to_list_ambiguous_next[account_id] = ambiguous - 1
                elif lost:
                    state.add_to_list_lost_response_next[account_id] = lost - 1
            if ambiguous:
                self._json(200, {"unexpected": True})
                return
            catalog_kind = {"movies": "movies", "shows": "tv", "anime": "anime"}[media_type]
            catalogue_row = next((row for row in CATALOG if row["endpoint_type"] == catalog_kind and row["ids"]["simkl_id"] == simkl_id), None)
            if catalogue_row is None:
                added_field = "shows" if media_type == "anime" else media_type
                not_found_field = "movies" if media_type == "movies" else "shows"
                self._json(200, {"added": {added_field: []}, "not_found": {
                    "movies": [{"ids": {"simkl": simkl_id}}] if not_found_field == "movies" else [],
                    "shows": [{"ids": {"simkl": simkl_id}}] if not_found_field == "shows" else [],
                    "episodes": [],
                }})
                return
            list_key = "shows" if media_type == "shows" else media_type
            actual_to = "watching" if media_type == "shows" and simkl_id == 9112 and to == "completed" else to
            with state.lock:
                library = state.media_libraries.setdefault(account_id, {}).setdefault(list_key, [])
                provider_field = "movie" if media_type == "movies" else "show"
                stored = next((row for row in library if _ids(media_type, row).get("simkl") == simkl_id), None)
                if stored is None:
                    stored = {provider_field: {"title": catalogue_row["title"], "ids": {"simkl": simkl_id}}, "status": actual_to}
                    library.append(stored)
                else:
                    stored["status"] = actual_to
                writes = state.status_writes.setdefault(account_id, [])
                writes.append({"media_type": media_type, "simkl_id": simkl_id, "to": actual_to})
            added_field = "shows" if media_type == "anime" else media_type
            added_row = {"to": actual_to, "ids": {"simkl": simkl_id}}
            if media_type == "anime":
                added_row["type"] = "show"
            response = {"added": {added_field: [added_row]}, "not_found": {"movies": [], "shows": [], "episodes": []}}
            if lost:
                self.close_connection = True
                try:
                    self.connection.shutdown(socket.SHUT_RDWR)
                except OSError:
                    pass
                self.connection.close()
                return
            self._json(200, response)

        def _history_request(self, endpoint: str):
            authorization = self.headers.get("Authorization", "")
            token = authorization.removeprefix("Bearer ") if authorization.startswith("Bearer ") else ""
            with state.lock:
                access = state.access_tokens.get(token)
                if access is None or access.revoked or access.mode == "revoked":
                    self._json(401, {"error": "invalid_token"})
                    return None
                account_id = access.identity.account_id
                counts = state.request_counts.setdefault(account_id, {})
                counts[endpoint] = counts.get(endpoint, 0) + 1
                limited = state.rate_limit_next.get(account_id, 0)
                if limited:
                    state.rate_limit_next[account_id] = limited - 1
                is_write = endpoint == "history"
                failure = state.history_fail_next.get(account_id, 0) if is_write else 0
                rejection = state.history_reject_next.get(account_id, 0) if is_write else 0
                lost_response = state.history_lost_response_next.get(account_id, 0) if is_write else 0
                delay_ms = state.history_delay_next_ms.pop(account_id, 0) if is_write else 0
                if not limited and failure:
                    state.history_fail_next[account_id] = failure - 1
                elif not limited and not failure and rejection:
                    state.history_reject_next[account_id] = rejection - 1
                elif not limited and not failure and not rejection and lost_response:
                    state.history_lost_response_next[account_id] = lost_response - 1
            if limited:
                self.send_response(429)
                self.send_header("Retry-After", "2")
                self.send_header("Content-Type", "application/json")
                self.send_header("Cache-Control", "no-store")
                self.send_header("Content-Length", str(len(b'{"error":"rate_limited"}')))
                self.end_headers()
                self.wfile.write(b'{"error":"rate_limited"}')
                return None
            if failure:
                self._json(503, {"error": "temporarily_unavailable"})
                return None
            if rejection:
                self._json(400, {"error": "wrong_parameter"})
                return None
            if delay_ms:
                time.sleep(delay_ms / 1000)
            return account_id, bool(lost_response)

        def _history_write(self) -> None:
            request = self._history_request("history")
            if request is None:
                return
            account_id, lose_response = request
            try:
                body = json.loads(self._body() or b"{}")
                if not isinstance(body, dict):
                    raise ValueError("history body must be an object")
                events = []
                counts = {"shows": 0, "anime": 0, "episodes": 0}
                for media_type in ("shows", "anime"):
                    rows = body.get(media_type, [])
                    if not isinstance(rows, list):
                        raise ValueError("history bucket must be an array")
                    for row in rows:
                        if not isinstance(row, dict):
                            raise ValueError("history item must be an object")
                        ids = row.get("ids")
                        simkl_id = ids.get("simkl") if isinstance(ids, dict) else None
                        if not isinstance(simkl_id, int) or isinstance(simkl_id, bool) or simkl_id <= 0:
                            raise ValueError("history item needs a numeric SIMKL ID")
                        if media_type == "shows":
                            seasons = row.get("seasons")
                            if not isinstance(seasons, list) or not seasons:
                                raise ValueError("TV history requires nested seasons and episodes")
                            for season in seasons:
                                if not isinstance(season, dict) or not isinstance(season.get("number"), int) or season["number"] < 0:
                                    raise ValueError("invalid TV season")
                                episodes = season.get("episodes")
                                if not isinstance(episodes, list) or not episodes:
                                    raise ValueError("TV history requires nested episodes")
                                coordinates = [(season["number"], episode) for episode in episodes]
                        else:
                            episodes = row.get("episodes")
                            if not isinstance(episodes, list) or not episodes:
                                raise ValueError("anime history requires flat episodes")
                            coordinates = [(None, episode) for episode in episodes]
                        for season_number, episode in coordinates:
                            if not isinstance(episode, dict) or not isinstance(episode.get("number"), int) or episode["number"] < 1:
                                raise ValueError("invalid history episode")
                            event = {
                                "media_type": media_type,
                                "simkl_id": simkl_id,
                                "episode": episode["number"],
                                "watched_at": episode.get("watched_at") or row.get("watched_at") or "2026-01-01T00:00:00Z",
                            }
                            if media_type == "shows":
                                event["season"] = season_number
                            events.append(event)
                        counts[media_type] += 1
                        counts["episodes"] += len(coordinates)
                if any(key not in {"shows", "anime", "movies"} for key in body):
                    raise ValueError("unsupported history bucket")
                if body.get("movies"):
                    raise ValueError("movie history is outside this fixture flow")
            except (ValueError, TypeError, json.JSONDecodeError):
                self._json(400, {"error": "empty_field"})
                return
            with state.lock:
                records = state.watched_history.setdefault(account_id, {})
                for event in events:
                    key = (event["media_type"], event["simkl_id"], event.get("season"), event["episode"])
                    records[key] = event
                    media_type = "anime" if event["media_type"] == "anime" else "shows"
                    rows = state.media_libraries.setdefault(account_id, {}).setdefault(media_type, [])
                    row = next((candidate for candidate in rows if _ids(media_type, candidate).get("simkl") == event["simkl_id"]), None)
                    if row is None:
                        row = {"show": {"ids": {"simkl": event["simkl_id"]}}, "status": "watching"}
                        rows.append(row)
                    if media_type == "anime":
                        episodes = row.setdefault("episodes", [])
                        episode = next((candidate for candidate in episodes if candidate.get("number") == event["episode"]), None)
                        if episode is None:
                            episode = {"number": event["episode"]}
                            episodes.append(episode)
                        episode["watched_at"] = event["watched_at"]
                        row["last_watched_at"] = max(row.get("last_watched_at") or "", event["watched_at"])
                        if row.get("next_to_watch") == f"E{event['episode']}":
                            row["next_to_watch"] = None
                            row["next_to_watch_info"] = None
                        continue
                    seasons = row.setdefault("seasons", [])
                    season = next((candidate for candidate in seasons if candidate.get("number") == event["season"]), None)
                    if season is None:
                        season = {"number": event["season"], "episodes": []}
                        seasons.append(season)
                    episodes = season.setdefault("episodes", [])
                    episode = next((candidate for candidate in episodes if candidate.get("number") == event["episode"]), None)
                    if episode is None:
                        episode = {"number": event["episode"]}
                        episodes.append(episode)
                    episode["watched_at"] = event["watched_at"]
                    row["last_watched_at"] = max(row.get("last_watched_at") or "", event["watched_at"])
                    if row.get("next_to_watch") == f"S{event['season']:02d}E{event['episode']:02d}":
                        row["next_to_watch"] = None
                        row["next_to_watch_info"] = None
            if lose_response:
                self.close_connection = True
                try:
                    self.connection.shutdown(socket.SHUT_RDWR)
                except OSError:
                    pass
                self.connection.close()
                return
            statuses = []
            for media_type in ("shows", "anime"):
                for row in body.get(media_type, []):
                    statuses.append({
                        "request": {**row, "type": "anime" if media_type == "anime" else "show", "rating": row.get("rating")},
                        "response": {
                            "status": row.get("status", "watching"),
                            "simkl_type": "anime" if media_type == "anime" else "tv",
                            "anime_type": row.get("anime_type") if media_type == "anime" else None,
                        },
                    })
            self._json(201, {
                "added": {"movies": 0, "shows": counts["shows"] + counts["anime"], "episodes": counts["episodes"], "statuses": statuses},
                "not_found": {"movies": [], "shows": [], "episodes": []},
            })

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
                media = body.get("media")
                activities = body.get("activities")
                target_account_id = int(body.get("account_id", account_id or state.account_id))
                rate_limit_next = body.get("rate_limit_next")
                fail_key = body.get("fail_key")
                fail_count = body.get("fail_count", 1)
                delay_key = body.get("delay_key")
                delay_ms = body.get("delay_ms", 0)
                history_fail_next = body.get("history_fail_next")
                history_reject_next = body.get("history_reject_next")
                history_lost_response_next = body.get("history_lost_response_next")
                history_delay_ms = body.get("history_delay_ms")
                rate_limit_key = body.get("rate_limit_key")
                rate_limit_count = body.get("rate_limit_count", 1)
                add_to_list_ambiguous_next = body.get("add_to_list_ambiguous_next")
                add_to_list_lost_response_next = body.get("add_to_list_lost_response_next")
                trending_unavailable_next = body.get("trending_unavailable_next")
                trending_malformed_next = body.get("trending_malformed_next")
                trending_oversize_next = body.get("trending_oversize_next")
                model_delay_next_ms = body.get("model_delay_next_ms")
                model_malformed_next = body.get("model_malformed_next")
                race_after = body.get("race_after")
                race_change = body.get("race_change")
                remove = body.get("remove")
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
                    if media is not None:
                        if not isinstance(media, dict) or any(
                            kind not in MEDIA_TYPES or not isinstance(rows, list)
                            or not all(isinstance(row, dict) for row in rows)
                            for kind, rows in media.items()
                        ):
                            raise ValueError("invalid media library")
                        state.media_libraries[target_account_id] = media
                    if activities is not None:
                        if not isinstance(activities, dict):
                            raise ValueError("invalid activities")
                        state.activities[target_account_id] = activities
                    if rate_limit_next is not None:
                        count = int(rate_limit_next)
                        if not 0 <= count <= 10:
                            raise ValueError("rate limit count out of bounds")
                        state.rate_limit_next[target_account_id] = count
                    if rate_limit_key is not None:
                        count = int(rate_limit_count)
                        if not isinstance(rate_limit_key, str) or not 0 <= count <= 10:
                            raise ValueError("catalog rate limit control out of bounds")
                        state.catalog_rate_limit_next[(target_account_id, rate_limit_key)] = count
                    if add_to_list_ambiguous_next is not None:
                        count = int(add_to_list_ambiguous_next)
                        if not 0 <= count <= 10:
                            raise ValueError("ambiguous write count out of bounds")
                        state.add_to_list_ambiguous_next[target_account_id] = count
                    if add_to_list_lost_response_next is not None:
                        count = int(add_to_list_lost_response_next)
                        if not 0 <= count <= 10:
                            raise ValueError("lost write count out of bounds")
                        state.add_to_list_lost_response_next[target_account_id] = count
                    for control_value, field_name in (
                        (trending_unavailable_next, "trending_unavailable_next"),
                        (trending_malformed_next, "trending_malformed_next"),
                        (trending_oversize_next, "trending_oversize_next"),
                    ):
                        if control_value is not None:
                            count = int(control_value)
                            if not 0 <= count <= 10:
                                raise ValueError("trending control count out of bounds")
                            setattr(state, field_name, count)
                    if model_malformed_next is not None:
                        count = int(model_malformed_next)
                        if not 0 <= count <= 10:
                            raise ValueError("model malformed count out of bounds")
                        state.model_malformed_next = count
                    if model_delay_next_ms is not None:
                        milliseconds = int(model_delay_next_ms)
                        if not 0 <= milliseconds <= 5000:
                            raise ValueError("model delay out of bounds")
                        state.model_delay_next_ms = milliseconds
                    if fail_key is not None:
                        count = int(fail_count)
                        if not isinstance(fail_key, str) or not 0 <= count <= 10:
                            raise ValueError("failure control out of bounds")
                        state.fail_next[(target_account_id, fail_key)] = count
                    if delay_key is not None:
                        milliseconds = int(delay_ms)
                        if not isinstance(delay_key, str) or not 0 <= milliseconds <= 2000:
                            raise ValueError("delay control out of bounds")
                        state.delay_next_ms[(target_account_id, delay_key)] = milliseconds
                    if history_fail_next is not None:
                        count = int(history_fail_next)
                        if not 0 <= count <= 10:
                            raise ValueError("history failure count out of bounds")
                        state.history_fail_next[target_account_id] = count
                    if history_reject_next is not None:
                        count = int(history_reject_next)
                        if not 0 <= count <= 10:
                            raise ValueError("history rejection count out of bounds")
                        state.history_reject_next[target_account_id] = count
                    if history_lost_response_next is not None:
                        count = int(history_lost_response_next)
                        if not 0 <= count <= 10:
                            raise ValueError("lost-response count out of bounds")
                        state.history_lost_response_next[target_account_id] = count
                    if history_delay_ms is not None:
                        milliseconds = int(history_delay_ms)
                        if not 0 <= milliseconds <= 5000:
                            raise ValueError("history delay out of bounds")
                        state.history_delay_next_ms[target_account_id] = milliseconds
                    if race_after is not None:
                        if not isinstance(race_after, str) or not isinstance(race_change, dict):
                            raise ValueError("invalid race control")
                        state.race_after[(target_account_id, race_after)] = race_change
                    if remove is not None:
                        if not isinstance(remove, dict):
                            raise ValueError("invalid remove control")
                        kind = remove.get("media_type")
                        simkl_id = remove.get("simkl_id")
                        if kind not in MEDIA_TYPES or not isinstance(simkl_id, int):
                            raise ValueError("invalid remove target")
                        rows = state.media_libraries.setdefault(target_account_id, {}).setdefault(kind, [])
                        rows[:] = [row for row in rows if _ids(kind, row).get("simkl") != simkl_id]
                        category = "tv_shows" if kind == "shows" else kind
                        activity = state.activities.setdefault(target_account_id, _default_activities())
                        activity.setdefault(category, {})["removed_from_list"] = remove.get(
                            "at", "2026-01-02T00:00:00Z",
                        )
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
