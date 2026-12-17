# spielerplus-import

A standalone, one-off migration tool that imports a club's members, events
(trainings/games), attendance, planned absences (including past ones), and
finances (the cashbox ledger, membership dues, and penalties) from
[SpielerPlus](https://www.spielerplus.de) into Teamverwaltung, ahead of real
users logging in for the first time.

This is its own Go module, separate from the main `backend`/`frontend`
modules and not part of their build or CI - see
`openspec/changes/spielerplus-data-migration/` (in the repo root) for the
full design and rationale.

## Important caveats before you run this

- **SpielerPlus has no public API.** This tool scrapes the same
  server-rendered HTML pages/ajax fragments a browser would. All four data
  sources (events, attendance, members, absences) are now grounded in real
  HAR captures that included response bodies, not guesses:
  - **Events and attendance** (`spielerplus/events.go`,
    `spielerplus/attendance.go`): the events list (`GET /events` plus
    `POST /events/ajaxgetevents`, JSON-enveloped, to page into history) and
    per-event attendance (`POST /events/ajaxgetparticipation`, also
    JSON-enveloped) match confirmed real markup, including that
    `ajaxgetparticipation` does return every team member's status grouped
    by status code (not just the logged-in user's own). Only "training"
    events were present in the capture (game/tournament/event types are
    still a guess). An event's location isn't on the list page at all - it's
    fetched from the event's own detail page (one extra request per event,
    same N+1 pattern as member emails below); a missing/failed fetch is
    logged and the event is still imported without a location, not skipped.
    A multi-day event (its end time showing a later date, e.g. a weekend
    tournament) is imported with a real end date, not collapsed onto its
    start day. Every imported event also gets the `event_teams` row
    Teamverwaltung now requires for it to be visible to its own team at
    all - written in the same transaction as the event itself, so a
    failure there is never left half-done.
  - **Members** (`spielerplus/members.go`): `GET /team` is the roster, but
    it does **not** show email addresses - each member's email only shows
    on their own profile page (`GET /user/view?id=...`), so the importer
    fetches one profile page per member. Only the account owner's own
    profile was captured, so it's unverified whether viewing *other*
    members' profiles shows their email the same way (a member with no
    visible email is skipped and logged, not imported without one).
  - **Absences** (`spielerplus/absences.go`): `GET /absence` renders every
    absence type as tabs in one page load; the importer reads the
    type-specific tabs (which together hold the full history) and skips the
    "Aktuell" (current) tab, which is a filtered subset. The "1 Tag pro
    Woche" (weekly-recurring) absence type had no real examples in the
    capture, so a recurring entry is expanded by weekday only if one can be
    detected in its reason text (e.g. "montags") - otherwise it's imported
    as a single literal date range and logged, rather than guessed wrong.
  - **Finances** (`spielerplus/teamfund.go`, `importrun/teamfund.go`):
    SpielerPlus moved its whole Mannschaftskasse to a new app under
    `/nu/teamfund` (the old `/cashbox`, `/cashbox/dues`,
    `/punishment-catalog/index` and `/punishments/index` pages now only
    redirect there). That app reads a JSON REST API
    (`https://teamplus-main.service.spielerplus.de/api/v1/teams/{team}/teamfund/...`),
    which this importer now uses directly - read-only, GET requests only -
    instead of scraping HTML. It authenticates with a 10-minute bearer token
    minted from the normal session via `GET /auth/refresh-token`, which
    also rotates the session cookies (see `SPIELERPLUS_SESSION_COOKIE_FILE`
    below). What gets imported:
    - **Dues** ("Beiträge"): one `contributions` row per due and member
      (name, amount, due date and archive flag from the due). Members
      exempted from a due are not imported.
    - **Penalty catalog**: fixed-amount entries become `penalties`; material
      entries (e.g. "Kuchen") are skipped, Teamverwaltung only tracks money.
    - **Punishments**: monetary ones become `penalty_assignments` (material
      ones are skipped and logged).
    - **Ledger**: every entry becomes a `transactions` row (deposit ->
      income, withdrawal -> expense; a reversed entry and its reversal net
      to zero and are both skipped). **Paid status is carried over**: a
      payment SpielerPlus allocated to a due/punishment is linked to the
      imported contribution/penalty assignment (`contribution_id` /
      `penalty_assignment_id`), which is exactly how Teamverwaltung derives
      paid status. A payment allocated to several dues at once is split
      into one linked transaction per allocation. The summary reports
      anything paid on SpielerPlus that could not be linked.
    - The teamfund API uses its own member ids, unrelated to the roster's,
      so finance records are matched to imported members **by name**
      (exact, then case/whitespace-insensitive, then SpielerPlus's
      "original name"). Unmatched ones are skipped and listed in the
      summary. Entries of members who already left the team are still
      imported as plain (unlinked) transactions with the member's name in
      the title, since Teamverwaltung's transactions have no member column.
    - Every imported transaction, contribution and penalty assignment gets
      a short "Importiert aus SpielerPlus (ID ...)" note/description, so you
      can trace an imported record back to its SpielerPlus id later.
  - **Member photos** (`spielerplus/members.go`, `storage/`): the `/team`
    roster page's own `.user-icon img` already carries each member's photo
    URL - no extra request needed to discover it (unlike email/birthday,
    which need the profile-page fetch). A member with no custom photo shows
    SpielerPlus's generic silhouette (`.../default.svg`), which is
    deliberately **not** imported as if it were a real photo. Uploading the
    photo itself is a separate, optional step - see "Member photos" below.
  - If a page's expected elements still aren't found on your account (a
    genuinely different SpielerPlus layout, a different display language,
    etc.), the tool fails loudly with an error naming the selector to fix,
    rather than silently importing nothing.
- **This writes directly to the Teamverwaltung database**, bypassing the
  backend's HTTP API. Always run with `--dry-run` first, and test against a
  disposable/staging database before running against production.

## Setup

1. **Capture a SpielerPlus session cookie.** Log into
   `https://www.spielerplus.de` in your browser, open DevTools -> Network
   (or Application -> Cookies), and copy the full `Cookie:` header value (or
   concatenate the relevant `name=value` pairs) sent with a request to
   spielerplus.de. Your SpielerPlus password is never entered into this
   tool. Alternatively, use the in-cluster login proxy (see "In-cluster run
   with the login proxy" below), which captures the cookie for you.
2. **Create the target team in Teamverwaltung first** (through the normal
   UI), along with any roles you want to map SpielerPlus roles onto (e.g. a
   "Trainer" role with `events:write`).
3. Copy `role-mapping.example.yaml` and adjust it to your team's roles.
4. Set the required environment variables:

   | Variable                    | Purpose                                                        |
   |------------------------------|-----------------------------------------------------------------|
   | `DATABASE_URL`               | Same Postgres DSN as the Teamverwaltung backend                 |
   | `TEAM_ID`                    | UUID of the already-created target team                         |
   | `SPIELERPLUS_SESSION_COOKIE` | The cookie header value captured above                          |
   | `SPIELERPLUS_SESSION_COOKIE_FILE` | Alternative to the above (recommended): a file holding the cookie header value, e.g. the one the login proxy writes. Cookies SpielerPlus rotates during the run are written back to it, so a later run (the real one after a dry run) still has a valid session. |
   | `ROLE_MAPPING_PATH`          | Path to your role-mapping YAML file                             |
   | `STATE_PATH`                 | Optional; defaults to `./spielerplus-import-state.json`         |
   | `SPIELERPLUS_REQUEST_DELAY`  | Optional; minimum gap between requests to SpielerPlus, as a Go duration (e.g. `1s`). Defaults to `500ms`. Set `0` to disable throttling entirely (not recommended - a full import issues one request per member's profile and per event's attendance, so this is what keeps the tool from hammering SpielerPlus in a tight loop). |
   | `SPIELERPLUS_EXPECTED_TEAM_NAME` | Optional; see "Which SpielerPlus team gets imported?" below. |
   | `S3_ENDPOINT`, `S3_BUCKET`, `S3_REGION`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_USE_PATH_STYLE` | Optional; see "Member photos" below. Same names/semantics as the backend's own object storage config (see the repo root `CLAUDE.md`) - point these at the same bucket the backend uses. |

## In-cluster run with the login proxy

The fastest way to (re-)run an import is fully inside the cluster, next to
the database, with the optional login proxy (`loginproxy/`) taking care of
the session cookie:

1. Adjust the `<-- adjust` lines in `deploy/debug-pod.yaml` and
   `deploy/loginproxy.yaml` (namespace, CNPG `-app` secret, `TEAM_ID`,
   expected team name, S3 settings/secret, ingress host), then:

   ```sh
   kubectl apply -f deploy/debug-pod.yaml -f deploy/loginproxy.yaml
   kubectl wait -n <ns> --for=condition=Ready pod/spielerplus-import-debug
   tar cf - --no-same-owner -C .. spielerplus-import | \
     kubectl exec -i -n <ns> spielerplus-import-debug -c builder -- tar xf - --no-same-owner -C /root
   kubectl exec -n <ns> spielerplus-import-debug -c builder -- sh -c \
     'cd /root/spielerplus-import && go build -o /work/spimport . && go build -o /work/loginproxy ./loginproxy'
   ```

   DB and S3 credentials reach the Pod only via `secretKeyRef`, and only
   the `builder` container gets them - the `loginproxy` container has none.
2. Open `https://<ingress host>/__import/` (LAN only), click "Bei
   SpielerPlus einloggen", log in, switch to the right team, and click
   through the pages listed there. The proxy writes your session cookie to
   `/secrets/cookie` (RAM-backed tmpfs, mode 0600) as soon as a page loads
   logged in, and saves every HTML/JSON response under `/secrets/capture/`
   so selectors can be checked against SpielerPlus's current markup -
   each capture is named by a plain sequence number (`0001.html`,
   `0002.json`, ...); `/secrets/capture/index.log` maps each number back
   to the method/path/status it came from. It
   never stores request bodies (your password), never logs headers or the
   cookie value. Don't log out of SpielerPlus afterwards - that ends the
   session the importer is about to use.
3. Run the import, reading the cookie from the file so it never appears on
   a command line or in an environment variable:

   ```sh
   kubectl exec -it -n <ns> spielerplus-import-debug -c builder -- bash -c \
     'cd /root/spielerplus-import && cp role-mapping.example.yaml role-mapping.yaml  # then edit
      SPIELERPLUS_SESSION_COOKIE_FILE=/secrets/cookie /work/spimport --dry-run'
   ```

   Then the same without `--dry-run`.
4. Clean up - this also wipes the cookie and the captures:

   ```sh
   kubectl delete -f deploy/loginproxy.yaml -f deploy/debug-pod.yaml
   ```

   Copy `STATE_PATH` out first (`kubectl cp`) if you want to re-run the
   import idempotently later.

## Member photos

Uploading photos is optional and only fills gaps: a newly created user, or
an existing one who has no photo yet, gets their SpielerPlus photo - a photo
someone already set in Teamverwaltung is never replaced (the same goes for
birthdays, which are only filled in where still empty). Set
`S3_ENDPOINT` and `S3_BUCKET` (plus credentials/region/path-style as your
object store needs) to the same values the Teamverwaltung backend itself
uses - leaving them unset skips photo import entirely (logged once at
startup), it does not fail the run.

When enabled, each such member's SpielerPlus photo (found directly on the
`/team` roster page, not a separate fetch) is downloaded, validated
(JPEG/PNG only, same 2 MB cap and pixel-count guard the backend's own photo
upload enforces), and uploaded under the same object key the backend itself
uses (`users/<id>/photo`) - so it shows up exactly like a normal
user-uploaded photo, no resizing performed (SpielerPlus already serves a
pre-sized 200x200 rendition). A member with no custom photo on SpielerPlus,
or any failure fetching/validating/uploading one, is logged and skipped
without affecting the rest of that member's import.

## Which SpielerPlus team gets imported?

SpielerPlus scopes every page this tool reads (events, attendance, roster,
absences) by whichever team is currently *active* in your SpielerPlus
session - there's no team id in any of the URLs to double check against, so
an account that manages more than one team could have the wrong one active
when its session cookie was captured.

Before writing anything, the tool fetches the active team's display name
(shown in SpielerPlus's own sidebar "Team wechseln" card) and:

- if `SPIELERPLUS_EXPECTED_TEAM_NAME` is set, compares it directly and
  aborts on a mismatch, without prompting - useful for repeat/non-interactive
  runs once you've confirmed the name once;
- otherwise, prints the detected name and asks for an explicit `y`/`yes` on
  stdin before continuing.

If it's the wrong team, switch at
[`https://www.spielerplus.de/site/select-team`](https://www.spielerplus.de/site/select-team)
in your browser, capture a fresh session cookie from that session, and start
over.

## Usage

```sh
cd tools/spielerplus-import
go build ./...

# Always start with a dry run: scrapes and validates everything, writes nothing.
DATABASE_URL=... TEAM_ID=... SPIELERPLUS_SESSION_COOKIE=... ROLE_MAPPING_PATH=./role-mapping.yaml \
  go run . --dry-run

# Once the dry-run summary looks right:
DATABASE_URL=... TEAM_ID=... SPIELERPLUS_SESSION_COOKIE=... ROLE_MAPPING_PATH=./role-mapping.yaml \
  go run .
```

The tool prints a summary of created/skipped records per entity type, and a
list of skip reasons (e.g. an absence that overlapped an existing one, or
attendance for a member not found on the imported roster).

It's safe to run more than once: users are deduplicated by email, attendance
by the database's own per-event-per-user uniqueness, and events/absences/
transactions/dues/the penalty catalog/penalty assignments via a local state
file (`STATE_PATH`) mapping SpielerPlus IDs to Teamverwaltung IDs - keep
that file around between runs.

## What imported users can do afterwards

Each imported member is matched to a Teamverwaltung account **by email**: if
one already exists (created by any means - a previous import run, an invite,
self-registration) it's reused as-is and just gets a membership in the target
team if it doesn't have one yet; only members with no matching account get a
new one. A newly created account has no usable password but an
already-verified email, so its owner can log in by using **"forgot
password"** with their email on the normal Teamverwaltung login page - no
self-registration needed. This matching is why fetching each member's email
from their profile page (see the members caveat above) matters even for
people who might already have an account.

## Testing

```sh
go test ./...
```

HTML parsing (`spielerplus/`) is tested against inline HTML fixtures. Once
you've captured real markup while fixing the members/absences selectors
(see caveats above), consider adding it as a fixture-backed test case too.
