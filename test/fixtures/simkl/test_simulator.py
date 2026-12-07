"""Focused end-to-end self-check for the local HTTPS OAuth fixture."""

import base64
import hashlib
from http.client import RemoteDisconnected
import json
import ssl
import tempfile
import threading
import unittest
from http.server import ThreadingHTTPServer
from pathlib import Path
from urllib.error import HTTPError, URLError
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

    def setUp(self):
        with self.state.lock:
            self.state.mode = "success"
            self.state.account_id = 123456
            self.state.account_type = "free"
            self.state.codes.clear()
            self.state.access_tokens.clear()
            self.state.refresh_tokens.clear()
            self.state.libraries.clear()
            self.state.media_libraries.clear()
            self.state.activities.clear()
            self.state.watched_history.clear()
            self.state.request_counts.clear()
            self.state.status_writes.clear()
            self.state.catalog_rate_limit_next.clear()
            self.state.add_to_list_ambiguous_next.clear()
            self.state.add_to_list_lost_response_next.clear()
            self.state.trending_unavailable_next = 0
            self.state.trending_malformed_next = 0
            self.state.trending_oversize_next = 0
            self.state.model_request_count = 0
            self.state.model_delay_next_ms = 0
            self.state.model_malformed_next = 0
            self.state.rate_limit_next.clear()
            self.state.fail_next.clear()
            self.state.delay_next_ms.clear()
            self.state.race_after.clear()
            self.state.history_fail_next.clear()
            self.state.history_reject_next.clear()
            self.state.history_lost_response_next.clear()
            self.state.history_delay_next_ms.clear()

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

    def test_persona_tokens_and_library_are_account_scoped(self):
        self.call("/__control", {"mode": "success", "account_id": "123456"})
        first = self._authorize_as(123456, "pro")
        second = self._authorize_as(654321, "vip")

        for tokens, account in ((first, (123456, "pro")), (second, (654321, "vip"))):
            status, _, body = self.call("/users/settings", headers={
                "Authorization": "Bearer " + tokens["access_token"],
            })
            self.assertEqual(status, 200)
            self.assertEqual(json.loads(body)["account"], {"id": account[0], "type": account[1]})

        status, _, body = self.call("/oauth/token", {
            "grant_type": "refresh_token", "redirect_uri": self.state.redirect_uri,
            "refresh_token": second["refresh_token"],
        }, headers={"Authorization": "Basic " + base64.b64encode(
            b"selfcheck-client:selfcheck-secret",
        ).decode()})
        self.assertEqual(status, 200)
        refreshed = json.loads(body)
        status, _, body = self.call("/users/settings", headers={
            "Authorization": "Bearer " + refreshed["access_token"],
        })
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["account"]["id"], 654321)

        self.call("/__control", {"account_id": "111"})
        self._json_call("/__control", {"library_account_id": 123456, "library": [{"id": 7, "title": "Admin"}]})
        self._json_call("/__control", {"library_account_id": 654321, "library": [{"id": 9, "title": "Member"}]})
        self.call("/oauth/revoke", {"client_id": "selfcheck-client", "client_secret": "selfcheck-secret", "token": first["access_token"]})

        for account_id, expected in ((123456, "Admin"), (654321, "Member")):
            status, _, body = self.call(f"/__library/{account_id}")
            self.assertEqual(status, 200)
            self.assertEqual(json.loads(body)["items"][0]["title"], expected)

    def test_sync_activity_delta_removal_quota_failure_and_race_controls(self):
        admin = self._authorize_as(123456, "free")
        member = self._authorize_as(654321, "pro")
        shows = [
            {"show": {"title": "Watching", "ids": {"simkl": 1001}}, "status": "watching", "_updated_at": "2026-01-03T00:00:00Z"},
            {"show": {"title": "Completed", "ids": {"simkl": 1002}}, "status": "completed", "_updated_at": "2026-01-01T00:00:00Z"},
        ]
        activities = _activities("2026-01-03T00:00:00Z")
        self._json_call("/__control", {
            "account_id": 123456, "media": {"shows": shows}, "activities": activities,
        })
        self._json_call("/__control", {
            "account_id": 654321,
            "media": {"shows": [{"show": {"title": "Member", "ids": {"simkl": 2001}}, "status": "watching"}]},
        })

        status, _, body = self._sync_call("/sync/activities", admin)
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["tv_shows"]["watching"], "2026-01-03T00:00:00Z")
        status, _, body = self._sync_call("/sync/all-items/shows?date_from=2026-01-02T00:00:00Z&status=watching", admin)
        self.assertEqual([row["show"]["ids"]["simkl"] for row in json.loads(body)["shows"]], [1001])
        status, _, body = self._sync_call("/sync/all-items/shows", member)
        self.assertEqual(json.loads(body)["shows"][0]["show"]["ids"]["simkl"], 2001)

        self._json_call("/__control", {"account_id": 123456, "remove": {"media_type": "shows", "simkl_id": 1001}})
        status, _, body = self._sync_call("/sync/all-items/shows?extended=simkl_ids_only", admin)
        self.assertEqual(json.loads(body)["shows"], [{"show": {"ids": {"simkl": 1002}}}])

        self._json_call("/__control", {"account_id": 123456, "rate_limit_next": 1})
        status, headers, _ = self._sync_call("/sync/activities", admin)
        self.assertEqual(status, 429)
        self.assertEqual(headers["Retry-After"], "2")
        self.assertEqual(self._sync_call("/sync/activities", admin)[0], 200)

        key = "all-items/shows?status=watching"
        self._json_call("/__control", {"account_id": 123456, "fail_key": key, "fail_count": 1})
        self.assertEqual(self._sync_call("/sync/all-items/shows?status=watching", admin)[0], 503)
        self.assertEqual(self._sync_call("/sync/all-items/shows?status=watching", admin)[0], 200)

        race_item = {"show": {"title": "Concurrent Edit", "ids": {"simkl": 1003}}, "status": "watching", "_updated_at": "2026-01-04T00:00:00Z"}
        self._json_call("/__control", {
            "account_id": 123456, "race_after": "activities",
            "race_change": {"media_type": "shows", "item": race_item},
        })
        self._sync_call("/sync/activities", admin)
        status, _, body = self._sync_call("/sync/all-items/shows?date_from=2026-01-03T00:00:00Z", admin)
        self.assertEqual(status, 200)
        self.assertIn(1003, [row["show"]["ids"]["simkl"] for row in json.loads(body)["shows"]])

        status, _, body = self.call("/__control/stats?account_id=123456")
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["requests"]["activities"], 4)
        status, _, body = self.call("/__control/stats?account_id=654321")
        self.assertEqual(json.loads(body)["requests"]["all-items/shows"], 1)

    def test_next_watch_provider_fields_are_optional_and_account_scoped(self):
        admin = self._authorize_as(123456, "free")
        member = self._authorize_as(654321, "pro")
        show_rows = [
            {"show": {"title": "Shared Title", "ids": {"simkl": 1001}}, "status": "watching", "last_watched_at": "2026-01-04T00:00:00Z", "next_to_watch": "S02E04", "next_to_watch_info": {"title": "Multi-season episode", "season": 2, "episode": 4, "date": "2026-01-05"}},
            {"show": {"title": "Shared Title", "ids": {"simkl": 1002}}, "status": "watching", "last_watched_at": "2026-01-03T00:00:00Z", "next_to_watch": "S01E02", "next_to_watch_info": {"title": "Different series episode", "season": 1, "episode": 2, "date": "2026-01-06"}},
            {"show": {"title": "Caught Up", "ids": {"simkl": 1003}}, "status": "watching", "next_to_watch": None, "seasons": [{"number": 1, "episodes": [{"number": 1, "watched_at": "2026-01-02T00:00:00Z"}]}]},
            {"show": {"title": "Unaired", "ids": {"simkl": 1004}}, "status": "watching", "next_to_watch": None, "next_to_watch_info": None},
            {"show": {"title": "Specials", "ids": {"simkl": 1005}}, "status": "watching", "next_to_watch": "S01E01", "next_to_watch_info": {"title": "Regular episode", "season": 1, "episode": 1, "date": "2026-01-07"}, "seasons": [{"number": 0, "episodes": [{"number": 1, "type": "special"}]}, {"number": 1, "episodes": [{"number": 1}]}]},
            {"show": {"title": "Missing Info", "ids": {"simkl": 1006}}, "status": "watching", "next_to_watch": "S03E01"},
            {"show": {"title": "Coordinate Mismatch", "ids": {"simkl": 1007}}, "status": "watching", "next_to_watch": "S01E03", "next_to_watch_info": {"title": "Provider mismatch", "season": 1, "episode": 4, "date": "2026-01-10"}},
            {"show": {"title": "Completed", "ids": {"simkl": 1008}}, "status": "completed", "next_to_watch": None, "next_to_watch_info": {"title": "Should not appear", "season": 1, "episode": 1, "date": "2025-12-01"}},
        ]
        anime_rows = [
            {"show": {"title": "Absolute Numbering", "ids": {"simkl": 2001}}, "status": "watching", "last_watched_at": "2026-01-08T00:00:00Z", "next_to_watch": "S01E05", "next_to_watch_info": {"title": "Anime Episode", "episode": 5, "date": "2026-01-09"}},
            {"show": {"title": "Anime Unsupported", "ids": {"simkl": 2002}}, "status": "watching", "next_to_watch": None},
            {"show": {"title": "Absolute Episode 403", "ids": {"simkl": 2003}}, "status": "watching", "next_to_watch": "E403", "next_to_watch_info": {"title": "Episode 403", "episode": 403, "date": "2026-01-10"}},
            {"show": {"title": "Ambiguous Numbering", "ids": {"simkl": 2004}}, "status": "watching", "next_to_watch": "S01E05", "next_to_watch_info": {"title": "Episode 5", "episode": 5, "date": "2026-01-11"}},
        ]
        self._json_call("/__control", {"account_id": 123456, "media": {"shows": show_rows, "anime": anime_rows}})
        self._json_call("/__control", {"account_id": 654321, "media": {"shows": [
            {"show": {"title": "Shared Title", "ids": {"simkl": 1001}}, "status": "watching", "next_to_watch": "S01E09", "next_to_watch_info": {"title": "Member episode", "season": 1, "episode": 9, "date": "2026-02-01"}},
        ]}})

        status, _, body = self._sync_call("/sync/all-items/shows?status=watching&next_watch_info=yes", admin)
        self.assertEqual(status, 200)
        shows = {row["show"]["ids"]["simkl"]: row for row in json.loads(body)["shows"]}
        self.assertEqual(shows[1001]["next_to_watch"], "S02E04")
        self.assertEqual(shows[1001]["next_to_watch_info"]["season"], 2)
        self.assertEqual(shows[1001]["last_watched_at"], "2026-01-04T00:00:00Z")
        self.assertEqual(shows[1002]["next_to_watch_info"]["episode"], 2)
        self.assertIsNone(shows[1003]["next_to_watch"])
        self.assertNotIn("next_to_watch_info", shows[1004])
        self.assertEqual(shows[1005]["next_to_watch"], "S01E01")
        self.assertEqual(shows[1006]["next_to_watch"], "S03E01")
        self.assertEqual(shows[1007]["next_to_watch"], "S01E03")
        self.assertEqual(shows[1007]["next_to_watch_info"]["episode"], 4)

        status, _, body = self._sync_call("/sync/all-items/anime?status=watching&next_watch_info=yes", admin)
        anime = {row["show"]["ids"]["simkl"]: row for row in json.loads(body)["anime"]}
        self.assertEqual(anime[2001]["next_to_watch_info"], {"title": "Anime Episode", "episode": 5, "date": "2026-01-09"})
        self.assertNotIn("next_to_watch_info", anime[2002])
        self.assertEqual(anime[2003]["next_to_watch"], "E403")
        self.assertEqual(anime[2003]["next_to_watch_info"], {"title": "Episode 403", "episode": 403, "date": "2026-01-10"})
        self.assertEqual(anime[2004]["next_to_watch"], "S01E05")
        self.assertEqual(anime[2004]["next_to_watch_info"]["episode"], 5)

        status, _, body = self._sync_call("/sync/all-items/shows?status=watching", member)
        member_row = json.loads(body)["shows"][0]
        self.assertEqual(member_row["show"]["ids"]["simkl"], 1001)
        self.assertEqual(member_row["next_to_watch"], "S01E09")
        self.assertNotIn("next_to_watch_info", member_row)
        status, _, body = self._sync_call("/sync/all-items/shows?next_watch_info=yes", admin)
        rows = {row["show"]["ids"]["simkl"]: row for row in json.loads(body)["shows"]}
        self.assertNotIn("next_to_watch_info", rows[1008])
        status, _, body = self._sync_call("/sync/all-items/shows?extended=simkl_ids_only", admin)
        self.assertNotIn("next_to_watch", json.loads(body)["shows"][0]["show"])

    def test_history_write_tv_nested_and_anime_flat_is_account_scoped(self):
        admin = self._authorize_as(123456, "free")
        member = self._authorize_as(654321, "pro")
        self._json_call("/__control", {"account_id": 123456, "media": {
            "shows": [{"show": {"title": "Fixture Show", "ids": {"simkl": 3001}}, "status": "watching", "next_to_watch": "S02E04", "next_to_watch_info": {"title": "Episode 4", "season": 2, "episode": 4}}],
            "anime": [{"show": {"title": "Fixture Anime", "ids": {"simkl": 3002}}, "status": "watching", "next_to_watch": "E403"}],
        }})
        tv_write = {"shows": [{"ids": {"simkl": 3001}, "seasons": [{
            "number": 2, "episodes": [{"number": 4, "watched_at": "2026-02-03T04:05:06Z"}],
        }]}]}
        status, _, body = self._sync_json_call("/sync/history", admin, tv_write)
        self.assertEqual(status, 201)
        tv_ack = json.loads(body)
        self.assertEqual(tv_ack["added"]["episodes"], 1)
        self.assertEqual(set(tv_ack["not_found"]), {"movies", "shows", "episodes"})
        self.assertNotIn("anime", tv_ack["not_found"])
        status, _, body = self._sync_call("/sync/all-items/shows?extended=full&include_all_episodes=original&episode_watched_at=yes", admin)
        row = json.loads(body)["shows"][0]
        self.assertEqual(row["show"]["ids"]["simkl"], 3001)
        self.assertEqual(row["seasons"][0]["episodes"], [{"number": 4, "watched_at": "2026-02-03T04:05:06Z"}])
        self.assertIsNone(row["next_to_watch"], "history write consumes only the exact matching TV marker")
        status, _, body = self._sync_call("/sync/all-items/shows?extended=full&include_all_episodes=original&episode_watched_at=yes", member)
        self.assertEqual(json.loads(body)["shows"], [])

        anime_write = {"anime": [{"ids": {"simkl": 3002}, "episodes": [{
            "number": 403, "watched_at": "2026-02-04T00:00:00Z",
        }]}]}
        status, _, body = self._sync_json_call("/sync/history", admin, anime_write)
        self.assertEqual(status, 201)
        anime_ack = json.loads(body)
        self.assertEqual(set(anime_ack["not_found"]), {"movies", "shows", "episodes"})
        self.assertNotIn("anime", anime_ack["not_found"])
        self.assertNotIn("anime", anime_ack["added"])
        self.assertEqual(anime_ack["added"]["shows"], 1)
        status, _, body = self._sync_call("/sync/all-items/anime?extended=full&episode_watched_at=yes", admin)
        row = json.loads(body)["anime"][0]
        self.assertEqual(row["show"]["ids"]["simkl"], 3002)
        self.assertEqual(row["episodes"], [{"number": 403, "watched_at": "2026-02-04T00:00:00Z"}])
        self.assertNotIn("seasons", row, "flat anime history stays seasonless")
        self.assertIsNone(row["next_to_watch"], "verified fixture write consumes the exact anime marker")
        status, _, body = self.call("/__control/stats?account_id=123456")
        stats = json.loads(body)
        self.assertEqual(stats["requests"]["history"], 2)
        self.assertEqual(len(stats["history"]), 2)
        self.assertEqual(stats["history"][1]["episode"], 403)
        self.assertEqual(stats["history"][1]["media_type"], "anime")
        self.assertNotIn("season", stats["history"][1], "anime history remains seasonless")

    def test_history_failure_reject_delay_and_lost_response_retry(self):
        admin = self._authorize_as(123456, "free")
        write = {"shows": [{"ids": {"simkl": 4001}, "seasons": [{
            "number": 1, "episodes": [{"number": 7, "watched_at": "2026-03-04T00:00:00Z"}],
        }]}]}
        self._json_call("/__control", {"account_id": 123456, "history_fail_next": 1})
        self.assertEqual(self._sync_json_call("/sync/history", admin, write)[0], 503)
        self.assertEqual(len(self.state.watched_history.get(123456, {})), 0)

        self._json_call("/__control", {"account_id": 123456, "history_reject_next": 1})
        self.assertEqual(self._sync_json_call("/sync/history", admin, write)[0], 400)
        self.assertEqual(len(self.state.watched_history.get(123456, {})), 0)

        self._json_call("/__control", {"account_id": 123456, "rate_limit_next": 1})
        status, headers, _ = self._sync_json_call("/sync/history", admin, write)
        self.assertEqual(status, 429)
        self.assertEqual(headers["Retry-After"], "2")
        self.assertEqual(len(self.state.watched_history.get(123456, {})), 0)

        self._json_call("/__control", {"account_id": 123456, "history_delay_ms": 15})
        self.assertEqual(self._sync_json_call("/sync/history", admin, write)[0], 201)
        self._json_call("/__control", {"account_id": 123456, "history_lost_response_next": 1})
        with self.assertRaises((URLError, RemoteDisconnected)):
            self._sync_json_call("/sync/history", admin, write)
        self.assertEqual(self._sync_json_call("/sync/history", admin, write)[0], 201)
        self.assertEqual(len(self.state.watched_history[123456]), 1)

        self._json_call("/__control", {"account_id": 123456, "fail_key": "all-items/shows", "fail_count": 1})
        query = "/sync/all-items/shows?extended=full&include_all_episodes=original&episode_watched_at=yes"
        self.assertEqual(self._sync_call(query, admin)[0], 503)
        status, _, body = self._sync_call(query, admin)
        self.assertEqual(status, 200)
        row = json.loads(body)["shows"][0]
        self.assertEqual(row["seasons"][0]["episodes"][0]["watched_at"], "2026-03-04T00:00:00Z")

        status, _, body = self.call("/__control/stats?account_id=123456")
        stats = json.loads(body)
        self.assertEqual(stats["requests"]["history"], 6)
        self.assertEqual(stats["requests"]["all-items/shows"], 2)

    def test_catalog_search_details_and_account_scoped_status_write(self):
        admin = self._authorize_as(123456, "free")
        member = self._authorize_as(654321, "pro")
        search = "/search/all?" + urlencode({"q": "Fixture Catalog Collision", "page": 1, "limit": 10})
        status, headers, body = self._catalog_call(search, admin)
        rows = json.loads(body)
        self.assertEqual(status, 200)
        self.assertEqual([row["endpoint_type"] for row in rows], ["movies", "tv", "anime"])
        self.assertEqual([row["year"] for row in rows], [2024, 2023, 2022])
        self.assertEqual(headers["X-Pagination-Page"], "1")
        self.assertEqual(headers["X-Pagination-Limit"], "10")
        self.assertEqual(headers["X-Pagination-Item-Count"], "3")
        self.assertEqual(rows[0]["ids"]["simkl_id"], 9111)
        self.assertNotIn("overview", rows[0], "detail metadata must not bloat search results")
        self.assertNotIn("runtime", rows[0], "detail metadata must not bloat search results")
        self.assertEqual(json.loads(self._catalog_call("/search/movie?q=Fixture%20Catalog%20Collision", admin)[2])[0]["year"], 2024)
        self.assertEqual(self._catalog_call("/search/tv?q=Fixture%20Catalog%20Collision", admin)[0], 200)
        self.assertEqual(json.loads(self._catalog_call("/search/tv?q=Fixture%20Catalog%20Collision", admin)[2])[0]["endpoint_type"], "tv")
        self.assertEqual(json.loads(self._catalog_call("/search/anime?q=Milo%20fixture%20no%20match", admin)[2]), [])

        status, _, body = self._catalog_call("/movies/9111?extended=full", admin)
        details = json.loads(body)
        self.assertEqual(status, 200)
        self.assertNotIn("movie", details, "detail records are direct, not wrapped")
        self.assertEqual(details["ids"]["simkl"], 9111)
        self.assertEqual(details["year"], 2024)
        self.assertEqual(details["overview"], "A detective returns to the city where a vanished film was last seen.")
        self.assertEqual(details["genres"], ["Mystery", "Drama"])
        self.assertEqual(details["runtime"], 112)
        self.assertEqual(details["ratings"]["simkl"]["rating"], 8.1)
        self.assertEqual(details["total_episodes"], 1)
        for route, year in (("tv", 2023), ("anime", 2022)):
            status, _, body = self._catalog_call(f"/{route}/9111?extended=full", admin)
            self.assertEqual(status, 200)
            typed_details = json.loads(body)
            self.assertNotIn(route, typed_details)
            self.assertEqual(typed_details["ids"]["simkl"], 9111)
            self.assertEqual(typed_details["year"], year)
        show_details = json.loads(self._catalog_call("/tv/9160?extended=full", admin)[2])
        self.assertEqual(show_details["title"], "Slice Sixteen Fixture Show")
        self.assertEqual(show_details["ids"]["simkl"], 9160)

        self._json_call("/__control", {"account_id": 654321, "add_to_list_ambiguous_next": 1})
        write = {"movies": [{"ids": {"simkl": 9111}, "to": "plantowatch"}]}
        self.assertEqual(self._sync_json_call("/sync/add-to-list", member, write)[0], 200)
        self.assertEqual(len(self.state.status_writes.get(654321, [])), 0)
        self.assertEqual(self._sync_json_call("/sync/add-to-list", member, write)[0], 200)
        self.assertEqual(self._sync_call("/sync/all-items/movies/all", member)[0], 200)
        member_items = json.loads(self._sync_call("/sync/all-items/movies/all", member)[2])["movies"]
        self.assertEqual(member_items[0]["status"], "plantowatch")
        self.assertEqual(member_items[0]["movie"]["ids"]["simkl"], 9111)
        self.assertEqual(json.loads(self._sync_call("/sync/all-items/movies/all", admin)[2])["movies"], [])

        status, _, body = self.call("/__control/stats?account_id=654321")
        stats = json.loads(body)
        self.assertEqual(stats["requests"]["add-to-list"], 2)
        self.assertEqual(stats["status_writes"], [{"media_type": "movies", "simkl_id": 9111, "to": "plantowatch"}])
        self.assertEqual(json.loads(self.call("/__control/stats?account_id=123456")[2])["status_writes"], [])

        anime_write = {"anime": [{"ids": {"simkl": 9111}, "to": "plantowatch"}]}
        status, _, body = self._sync_json_call("/sync/add-to-list", member, anime_write)
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["added"]["shows"][0], {
            "to": "plantowatch", "ids": {"simkl": 9111}, "type": "show",
        })

        coerced = {"shows": [{"ids": {"simkl": 9112}, "to": "completed"}]}
        status, _, body = self._sync_json_call("/sync/add-to-list", admin, coerced)
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["added"]["shows"][0]["to"], "watching")
        admin_items = json.loads(self._sync_call("/sync/all-items/shows/all", admin)[2])["shows"]
        self.assertEqual(admin_items[0]["status"], "watching")

        self._json_call("/__control", {"account_id": 123456, "rate_limit_key": "search/movie", "rate_limit_count": 1})
        status, headers, _ = self._catalog_call("/search/movie?q=Fixture", admin)
        self.assertEqual(status, 429)
        self.assertEqual(headers["Retry-After"], "2")
        self.assertEqual(self._catalog_call("/search/movie?q=Fixture", admin)[0], 200)

    def test_today_trending_feed_cache_headers_unavailable_and_bounds(self):
        status, headers, body = self.call("/discover/trending/today_100.json")
        feed = json.loads(body)
        self.assertEqual(status, 200)
        self.assertEqual(headers["Last-Modified"], simulator.TRENDING_LAST_MODIFIED)
        self.assertEqual({key: len(feed[key]) for key in ("tv", "anime", "movies")}, {"tv": 100, "anime": 100, "movies": 100})
        featured_movie = feed["movies"][0]
        self.assertEqual(featured_movie["ids"]["simkl_id"], 9111)
        self.assertEqual(featured_movie["title"], "Fixture Catalog Collision")
        self.assertEqual(featured_movie["runtime"], "112m")
        self.assertEqual(featured_movie["genres"], ["Mystery", "Drama"])
        self.assertNotIn("poster", featured_movie, "the featured Discovery title exercises missing-art rendering")
        short_movie = feed["movies"][1]
        self.assertEqual(short_movie["ids"]["simkl_id"], 9113)
        self.assertEqual(short_movie["runtime"], "82m")
        self.assertEqual(short_movie["genres"], ["Mystery", "Drama"])
        self.assertEqual(feed["tv"][0]["ids"]["simkl_id"], 9111)
        self.assertEqual(feed["tv"][1]["ids"]["simkl_id"], 9160)
        self.assertNotIn("poster", feed["tv"][1])
        self.assertEqual(feed["anime"][0]["ids"]["simkl_id"], 9111)
        self.assertTrue(all("poster" not in row for rows in feed.values() for row in rows))

        status, headers, body = self.call("/discover/trending/today_100.json", headers={
            "If-Modified-Since": simulator.TRENDING_LAST_MODIFIED,
        })
        self.assertEqual(status, 304)
        self.assertEqual(headers["Last-Modified"], simulator.TRENDING_LAST_MODIFIED)
        self.assertEqual(body, b"")

        self._json_call("/__control", {"trending_unavailable_next": 1})
        self.assertEqual(self.call("/discover/trending/today_100.json")[0], 503)
        self.assertEqual(self.call("/discover/trending/today_100.json")[0], 200)
        self._json_call("/__control", {"trending_malformed_next": 1})
        self.assertEqual(self.call("/discover/trending/today_100.json")[2], b'{"tv":')
        self._json_call("/__control", {"trending_oversize_next": 1})
        self.assertGreater(len(self.call("/discover/trending/today_100.json")[2]), 1024 * 1024)

    def test_model_compatible_fixture_is_grounded_and_does_not_retain_content(self):
        messages = [
            {"role": "system", "content": "system prompt"},
            {"role": "user", "content": json.dumps({
                "text": "Give me a short sci-fi show",
                "candidates": [
                    {"key": "c1", "type": "movie", "title": "Fixture Catalog Collision"},
                    {"key": "c2", "type": "show", "title": "Fixture Catalog Collision"},
                ],
            })},
        ]
        status, _, body = self._model_call({"model": "fixture", "messages": messages, "stream": False})
        self.assertEqual(status, 200)
        completion = json.loads(body)
        content = json.loads(completion["choices"][0]["message"]["content"])
        self.assertEqual(content["reply"], "Start with the fixture sci-fi series.")
        self.assertEqual(content["recommendations"][0]["key"], "c2")

        messages[-1]["content"] = json.dumps({
            "text": "Something lighter",
            "candidates": [{"key": "c1", "type": "show", "title": "Fixture Catalog Collision"}],
        })
        status, _, body = self._model_call({"model": "fixture", "messages": messages, "stream": False})
        self.assertEqual(status, 200)
        content = json.loads(json.loads(body)["choices"][0]["message"]["content"])
        self.assertEqual(content["reply"], "Try this lighter pick from the SIMKL chart.")
        self.assertEqual(content["recommendations"][0]["key"], "c1")
        self.assertNotIn("proposal", content, "ordinary replies have no action offers")

        messages[-1]["content"] = json.dumps({
            "text": "Add Fixture Catalog Collision to my Watchlist",
            "candidates": [{"key": "c9", "type": "show", "title": "Fixture Catalog Collision",
                            "offer": {"action": "watchlist", "status": "plantowatch", "current_status": None}}],
        })
        status, _, body = self._model_call({"model": "fixture", "messages": messages, "stream": False})
        self.assertEqual(status, 200)
        content = json.loads(json.loads(body)["choices"][0]["message"]["content"])
        self.assertEqual(content["proposal"], {"key": "c9"})

        messages[-1]["content"] = json.dumps({
            "text": "Mark Slice Sixteen Fixture Show S2E4 watched",
            "candidates": [{"key": "c10", "type": "show", "title": "Slice Sixteen Fixture Show",
                            "offer": {"action": "episode_watched", "numbering": "season", "season": 2, "number": 4}}],
        })
        status, _, body = self._model_call({"model": "fixture", "messages": messages, "stream": False})
        self.assertEqual(status, 200)
        content = json.loads(json.loads(body)["choices"][0]["message"]["content"])
        self.assertEqual(content["proposal"], {"key": "c10"})

        status, _, body = self.call("/__control/stats?account_id=123456")
        stats = json.loads(body)
        self.assertEqual(stats["model_requests"], 4)
        self.assertNotIn("prompts", stats)
        self.assertNotIn("replies", stats)

        self._json_call("/__control", {"model_malformed_next": 1})
        status, _, body = self._model_call({"model": "fixture", "messages": messages, "stream": False})
        self.assertEqual(status, 200)
        with self.assertRaises(json.JSONDecodeError):
            json.loads(body)

        self._json_call("/__control", {"model_delay_next_ms": 1})
        status, _, body = self._model_call({"model": "fixture", "messages": messages, "stream": False})
        self.assertEqual(status, 200)
        stats = json.loads(self.call("/__control/stats?account_id=123456")[2])
        self.assertEqual(stats["model_requests"], 6)

    def test_tonight_selector_returns_only_supplied_candidate_and_evidence_ids(self):
        prompt = {
            "constraints": {"media_types": ["movie"]},
            "candidates": [
                {"key": "opaque-candidate-17", "facts": [
                    {"id": "opaque-evidence-4", "kind": "genre", "value": "Mystery"},
                    {"id": "opaque-evidence-5", "kind": "runtime", "value": "82 minutes"},
                ]},
                {"key": "opaque-candidate-18", "facts": [
                    {"id": "opaque-evidence-6", "kind": "genre", "value": "Drama"},
                ]},
            ],
        }
        messages = [
            {"role": "system", "content": "Return only verified opaque IDs."},
            {"role": "user", "content": json.dumps(prompt)},
        ]
        status, _, body = self._model_call({
            "model": "fixture", "messages": messages, "stream": False,
        })
        self.assertEqual(status, 200)
        response = json.loads(body)
        selection = json.loads(response["choices"][0]["message"]["content"])
        self.assertEqual(selection, {
            "candidate_key": "opaque-candidate-17",
            "evidence_ids": ["opaque-evidence-4"],
        })
        stats = json.loads(self.call("/__control/stats?account_id=123456")[2])
        self.assertEqual(stats["model_requests"], 1)
        self.assertNotIn("prompts", stats)
        self.assertNotIn("replies", stats)
        self.assertNotIn("opaque-candidate-17", json.dumps(stats))
        self.assertNotIn("opaque-evidence-4", json.dumps(stats))

    @classmethod
    def _model_call(cls, payload, token="fixture-model-key"):
        request = Request(cls.origin + "/v1/chat/completions", data=json.dumps(payload).encode(), headers={
            "Authorization": "Bearer " + token,
            "Content-Type": "application/json",
            "Accept": "application/json",
        })
        try:
            with cls.opener.open(request) as response:
                return response.status, response.headers, response.read()
        except HTTPError as error:
            return error.code, error.headers, error.read()

    def _authorize_as(self, account_id, account_type):
        verifier = "persona-verifier-that-is-long-enough-for-pkce"
        challenge = base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).rstrip(b"=").decode()
        query = urlencode({
            "client_id": "selfcheck-client", "redirect_uri": self.state.redirect_uri,
            "response_type": "code", "scope": "media:read media:write", "state": "persona-state",
            "code_challenge": challenge, "code_challenge_method": "S256",
            "fixture_account_id": account_id, "fixture_account_type": account_type,
        })
        status, headers, _ = self.call("/oauth/authorize?" + query)
        self.assertEqual(status, 302)
        code = parse_qs(urlsplit(headers["Location"]).query)["code"][0]
        status, _, body = self.call("/oauth/token", {
            "grant_type": "authorization_code", "client_id": "selfcheck-client",
            "client_secret": "selfcheck-secret", "code": code,
            "redirect_uri": self.state.redirect_uri, "code_verifier": verifier,
        })
        self.assertEqual(status, 200)
        return json.loads(body)

    @classmethod
    def _json_call(cls, path, value):
        request = Request(cls.origin + path, data=json.dumps(value).encode(), headers={
            "Content-Type": "application/json",
        })
        with cls.opener.open(request) as response:
            return response.status, response.headers, response.read()

    @classmethod
    def _sync_call(cls, path, tokens):
        return cls.call(path, headers={"Authorization": "Bearer " + tokens["access_token"], "simkl-api-key": "selfcheck-client"})

    @classmethod
    def _catalog_call(cls, path, tokens):
        return cls.call(path, headers={"Authorization": "Bearer " + tokens["access_token"], "simkl-api-key": "selfcheck-client"})

    @classmethod
    def _sync_json_call(cls, path, tokens, value):
        request = Request(cls.origin + path, data=json.dumps(value).encode(), headers={
            "Authorization": "Bearer " + tokens["access_token"],
            "simkl-api-key": "selfcheck-client",
            "Content-Type": "application/json",
        })
        try:
            with cls.opener.open(request) as response:
                return response.status, response.headers, response.read()
        except HTTPError as error:
            return error.code, error.headers, error.read()


def _activities(stamp):
    return {
        "all": stamp,
        "tv_shows": {"all": stamp, "watching": stamp, "completed": stamp, "removed_from_list": stamp},
        "movies": {"all": stamp, "completed": stamp, "plantowatch": stamp, "removed_from_list": stamp},
        "anime": {"all": stamp, "watching": stamp, "completed": stamp, "plantowatch": stamp, "removed_from_list": stamp},
    }


if __name__ == "__main__":
    unittest.main()
