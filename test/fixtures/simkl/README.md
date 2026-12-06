# Local SIMKL OAuth fixture

This stdlib-only HTTPS server models the OAuth V2 endpoints used by the SIMKL
sign-in flow. It is for local tests only; it does not contact SIMKL or change
production configuration.

Start it with the exact callback URL registered by the API test:

```sh
python3 test/fixtures/simkl/simulator.py \
  --redirect-uri https://milo.test/api/v1/auth/simkl/callback \
  --port 8443
```

The server binds `0.0.0.0` and reports loopback and Android emulator origins.
The generated one-day certificate is also the fixture CA and includes SANs for
`localhost`, `127.0.0.1`, and `10.0.2.2`. Its private key and certificate live
in a temporary directory and are removed when the process exits. The printed
certificate path can be used to set the app test's `MILO_TEST_CA_BASE64`, for
example with `base64 -w0 <certificate-path>`. Do not reuse these credentials or
certificate outside local tests.

For a test API and simulator that both need to be trusted by the app, create one
ephemeral certificate/key pair and pass them to both HTTPS listeners (the cert
must include the `10.0.2.2` SAN):

```sh
openssl req -x509 -newkey rsa:2048 -nodes -days 1 \
  -keyout /tmp/milo-fixture-key.pem -out /tmp/milo-fixture-ca.pem \
  -subj '/CN=Milo local fixture' \
  -addext 'subjectAltName=DNS:localhost,IP:127.0.0.1,IP:10.0.2.2' \
  -addext 'basicConstraints=critical,CA:TRUE' \
  -addext 'keyUsage=critical,digitalSignature,keyEncipherment,keyCertSign'
```

Pass that pair to the simulator with `--cert` and `--key`, configure the API
test TLS listener with the same pair, and base64 encode the PEM certificate for
`MILO_TEST_CA_BASE64`. Keep these files in a temporary test directory and
delete them after the test run.

Example shared fixture launch (API TLS listener on port `18443`, simulator on
`18444`; start the API using the same cert/key before running the app test):

```sh
fixture_dir="$(mktemp -d "${TMPDIR:-/tmp}/milo-simkl.XXXXXX")"
cleanup_fixture() {
  if [ -n "${simulator_pid:-}" ]; then kill "$simulator_pid" 2>/dev/null || true; fi
  rm -rf "$fixture_dir"
}
trap cleanup_fixture EXIT INT TERM
openssl req -x509 -newkey rsa:2048 -nodes -days 1 \
  -keyout "$fixture_dir/key.pem" -out "$fixture_dir/ca.pem" \
  -subj '/CN=Milo local fixture' \
  -addext 'subjectAltName=DNS:localhost,IP:127.0.0.1,IP:10.0.2.2' \
  -addext 'basicConstraints=critical,CA:TRUE' \
  -addext 'keyUsage=critical,digitalSignature,keyEncipherment,keyCertSign'
export MILO_TEST_OAUTH_ORIGIN=https://10.0.2.2:18444
export MILO_TEST_CA_BASE64="$(base64 -w0 "$fixture_dir/ca.pem")"
python3 test/fixtures/simkl/simulator.py \
  --host 0.0.0.0 --port 18444 \
  --redirect-uri https://10.0.2.2:18443/api/v1/auth/simkl/callback \
  --cert "$fixture_dir/ca.pem" --key "$fixture_dir/key.pem"
```

The simulator runs in the foreground. Run the API and app journey in the same
test environment so the shared `MILO_TEST_CA_BASE64` remains available; stopping
the fixture shell removes the temporary certificate and key. Set
`MILO_TEST_INSTANCE_URL` and `MILO_TEST_SETUP_CREDENTIAL` from the test API
startup entrypoint.

The simulator defaults to client ID `milo-fixture-client` and secret
`milo-fixture-secret`. Configure the API's test-only provider injection with
those values and URLs rooted at the chosen fixture origin. The callback's
`redirect_uri` must match `--redirect-uri` byte for byte. `/oauth/authorize`
validates S256 PKCE, scope, state, client ID, and redirect; `/oauth/token`
supports one-use authorization codes and non-rotating refresh tokens;
`/users/settings` returns a numeric account ID and account type;
`/oauth/revoke` revokes access and refresh tokens. Token and revoke requests
accept normal URL-encoded OAuth fields and either body credentials or HTTP
Basic client authentication. Token responses are JSON with the returned scope.

Failure modes can be selected at startup with `--mode` or changed while the
server is running by POSTing JSON or form data to `/__control` from loopback.
Supported modes are `success`, `token-error`, `wrong-scope`, `bad-identity`,
`revoked`, `callback-state-mismatch`, `callback-issuer-mismatch`, and
`callback-error`. Controls also accept `account_id` and `account_type` (`free`,
`pro`, or `vip`). For example:

```sh
curl -sk https://127.0.0.1:8443/__control \
  -H 'Content-Type: application/json' -d '{"mode":"wrong-scope"}'
```

For multi-account app journeys, the local browser adapter may append
`fixture_account_id` and `fixture_account_type` to an authorization URL. The
simulator binds that identity to the authorization code and resulting tokens,
so separate logins remain isolated when the default account changes. These
selector parameters are fixture-only. Seed account-specific upstream lists
through loopback `POST /__control` with JSON fields `library_account_id` and
`library`, then inspect them through `GET /__library/{account_id}`. Revoking a
token does not alter the stored list.

Slice 05 sync routes require the access token returned for that account:
`GET /sync/activities` and `GET /sync/all-items/{shows,movies,anime}`. They
return account-specific data. Full pulls omit `date_from`; delta pulls filter
the fixture-only `_updated_at` marker, which is stripped from responses.
`extended=simkl_ids_only` returns current IDs, while `status` filters a pull.

The loopback control endpoint also accepts `media` (an object containing
`shows`, `movies`, and/or `anime` row arrays), `activities`, `remove`,
`rate_limit_next` (0–10), `fail_key` plus `fail_count` (0–10), `delay_key` plus
`delay_ms` (0–2000), and `race_after` plus `race_change`. Request keys use
`activities` or `all-items/shows`, optionally followed by `?status=watching`.
`GET /__control/stats?account_id=...` reports per-account counts. A rate-limited
request returns `429` with `Retry-After: 2`; failures return `503`. Race changes
apply immediately after the selected successful response.

Slice 07 models `POST /sync/history` for nested TV seasons/episodes and flat
anime episode numbers. Writes persist per account and appear in full
`all-items` responses with episode `watched_at` values. An exact matching
`next_to_watch` marker is cleared when its episode is recorded. The loopback
control accepts `history_fail_next` (503 before write), `history_reject_next`
(400 before write), `history_lost_response_next` (apply once, then drop the
connection), and `history_delay_ms` (0–5000). Use `fail_key` such as
`all-items/anime` or `all-items/shows` to fail the authoritative readback.
`GET /__control/stats?account_id=...` includes request counts and exact history
records for that account. Repeating an applied write is idempotent by media ID
and episode coordinates.

For next-episode cases, seed `next_to_watch`, `next_to_watch_info`,
`last_watched_at`, and optional `seasons` on per-account media rows. The standard
response keeps `next_to_watch` and `last_watched_at`; `next_to_watch_info` is
included only with `?next_watch_info=yes`, only for `watching` rows, and is
omitted when null. Anime info rows omit `season`. The self-check covers
caught-up and unaired rows, specials, missing info, mismatched coordinates,
same-title/different-ID rows, same-ID/account isolation, and anime absolute
episode numbering (`E403`) plus an ambiguous `S01E05` shape.

Slice 11 models the local catalog routes used by the app: bearer-authenticated
`GET /search/{movie,tv,anime,all}` returns the provider's flat array with
`endpoint_type` and `ids.simkl_id`; `GET /movies/{id}`, `/tv/{id}`, and
`/anime/{id}` return direct title records with `ids.simkl`. The built-in
`Fixture Catalog Collision` entries share SIMKL ID `9111` across movie (2024),
TV (2023), and anime (2022), while search text with no match returns `[]`.
`POST /sync/add-to-list` applies one typed status per account and
`GET /sync/all-items/{movies,shows,anime}/all` exposes that account's result.
Successful anime writes are normalized into `added.shows` with `type: show`;
the airing TV seed at ID `9112` models the provider returning `watching` when
`completed` is requested. `GET /__control/stats?account_id=...` includes
`status_writes` alongside request counts. Catalog-specific controls accept
`rate_limit_key` plus `rate_limit_count` (for example `search/movie`),
`add_to_list_ambiguous_next`, and `add_to_list_lost_response_next`.

Slice 12 models the public `GET /discover/trending/today_100.json` feed with
100 ordered rows each under `tv`, `anime`, and `movies`. The feed's first row
in each section is the existing SIMKL ID `9111` catalog collision, with
relative item URLs and no poster fields so local app journeys use fallback art
without CDN requests. The movie rows carry verified fixture facts for local
Tonight tests: ID `9111` has a verified 112-minute runtime and `Mystery`/`Drama`
genres, while the second movie, `Fixture Quick Mystery` (ID `9113`), has an
82-minute runtime and the same genres. The trending feed encodes these
durations as strings (`112m` and `82m`). Both rows therefore provide a verified
`Mystery` match for the group-genre prompt. The fixture has no verified
content-limit facts, so those hard filters can still produce no fit. The
catalog title-detail fixture keeps runtime as an integer number of minutes. Its deterministic `Last-Modified` is
`Mon, 30 Nov 2026 00:00:00 GMT`; a matching `If-Modified-Since` returns an
empty `304`. Loopback controls accept `trending_unavailable_next` (one-shot
503), `trending_malformed_next`, and `trending_oversize_next` for bounded
upstream-response checks. The feed self-check covers the three sections,
missing art, conditional caching, unavailable recovery, malformed data, and an
oversized response.

Slice 15 also exposes an OpenAI-compatible `POST /v1/chat/completions` endpoint
on the same local HTTPS origin. Configure the test API's compatible model
endpoint as `https://127.0.0.1:<port>/v1/chat/completions`, use any synthetic
API key, and trust the fixture certificate in the test-only model transport.
The fixture accepts a bounded JSON request with `model`, `messages`, and
`stream: false`, and returns the standard one-choice Chat Completions envelope.
It reads only the final user message's structured `text` and candidate list to
select a deterministic reply and an existing `key` for the `show` candidate
`Fixture Catalog Collision` (SIMKL ID `9111`). The sample journey replies are
`Start with the fixture sci-fi series.` and `Try this lighter pick from the
SIMKL chart.` for its initial and refinement turns. Other turns receive a
generic grounded fixture reply; no recommendation is returned if the expected
candidate is absent.

The model route requires a nonempty Bearer header but does not validate or
retain its value. Loopback controls accept `model_delay_next_ms` (0–5000) and
`model_malformed_next` (0–10) to inject delay or malformed JSON responses.
`GET /__control/stats?account_id=...` reports only the aggregate
`model_requests` count for this simulator process; it does not store prompts,
replies, model names, or authorization headers. This deterministic endpoint
is a local test adapter, not a hosted model or provider-compatibility claim.

When the API supplies a prevalidated `offer` on a candidate, the model fixture
returns only that candidate's opaque key as `proposal.key`; supported fixture
offers are `watchlist` and `episode_watched`. It never invents an offer or
copies provider IDs into its response. The catalog also includes the no-poster
TV title `Slice Sixteen Fixture Show` (SIMKL ID 9160) used by the action
confirmation integration fixture.

Run the focused local HTTPS self-check with:

```sh
python3 -m unittest discover -s test/fixtures/simkl -p 'test_*.py'
```
