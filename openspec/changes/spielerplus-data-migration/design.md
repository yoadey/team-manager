## Context

Teamverwaltung's backend (`backend/`) has no bulk-import endpoint, no "pending member
without a user account" concept (`memberships.user_id` is `NOT NULL`), and no
external-ID columns for reconciling re-imports (see `backend/internal/db/migrations/00001_init.sql`).
SpielerPlus has no documented/public API: several community projects
(`christianwehe/calendar-sync`, `janic0/autospieler`, `DrTobe/dauerzusagesendung`)
confirm it's a server-rendered Yii2 app, scraped via a logged-in HTTP session rather
than called via JSON API. From those projects we already know concrete details for
login and events/attendance; absences and the member/role list have no reference and
must be reverse-engineered live against a real account during implementation.

A first HAR capture of a live session (browsing events, a training's participation
widget, and the absences pages) confirmed several endpoints directly, though it did
not include response bodies (headers/URLs only): `GET /events` (initial page)
followed by `POST /events/ajaxgetevents` (`offset`/`old` form fields) is how the real
frontend pages both forward and backward through history - answering what was
previously an open question about reaching historical events. `POST
/events/ajaxgetparticipation` (`eventid`/`eventtype` form fields) is the real
per-event attendance endpoint. `GET /absence` (not `/absences`) is the real absences
list, with `GET /absence/update?id=...` as a per-record detail/edit page. `GET /team`
is the best candidate for the member roster (a `GET /site/team` was also observed and
returns 200, role unconfirmed).

A second HAR capture (of the same kind of session, this time exported with response
bodies included) confirmed the actual markup for events and attendance, closing what
were previously open questions there: events are `div.panel[id="event-{type}-{id}"]`
with the title under `.panel-heading-text .panel-title`, the year-less date ("DD.MM",
no trailing dot - the earlier guessed format had one) under `.panel-heading-info
.panel-subtitle`, and up to three `.event-time-item .event-time-value` elements for
meet/start/end times, read positionally rather than by their German label text so
parsing doesn't depend on the account's display language. `ajaxgetevents` and
`ajaxgetparticipation` both turned out to return a JSON envelope
(`{"html": "...", "count": N}` / `{"html": "..."}`), not raw HTML - `count` is the
authoritative end-of-pagination signal. Critically, `ajaxgetparticipation`'s HTML
groups *every* team member by status under `<div id="{code}-parti-collapse">`,
confirming it's the trainer/full-roster view this importer needs, not a self-only one
as the earlier open question worried - the numeric group code (not the localized label
text) maps 1:1 onto Teamverwaltung's `attendance.status` enum, including SpielerPlus's
own "Nicht nominiert" group mapping directly onto `not_nominated`. `spielerplus/events.go`
and `spielerplus/attendance.go` were rewritten to match. This second capture was
truncated before reaching the member roster or absences pages, so those two remain
unverified guesses (see tasks.md 2.4/2.5).

A third round of HAR captures (`/team`, `/user/view?id=...`, and `/absence`, all with
response bodies) closed those two remaining gaps. `GET /team` is the roster
(`.team-list-item` rows), but - unexpectedly - it does not show member email
addresses at all; those only appear on a member's own profile page
(`GET /user/view?id=...`) as a `mailto:` link, so `FetchMembers` now does one roster
fetch plus one profile fetch per member. Only the account owner's own profile was
captured, so it's unverified whether viewing another member's profile shows their
email the same way (role/privacy-based visibility could differ) - a member with no
visible email is skipped and logged rather than imported without one.
`GET /absence` turned out to render every absence type as tab-panes
(`#absence-tab0`..`#absence-tab5`) in a single page load, with no separate pagination
call: tab0 ("Aktuell") is a filtered "currently relevant" subset - confirmed by
cross-checking row counts, tab0's count exactly equals the type tabs' total minus the
type tabs' own count, i.e. every tab0 row is a duplicate of one already in its type
tab - so the importer reads tabs 1-5 (which together hold the complete history) and
skips tab0. Each absence's date range ("02.08 - 09.08.26") has an inconsistent format:
the end date carries a 2-digit year, the start date doesn't and is resolved against
the end date's year (adjusted back a year if that would put start after end, handling
a Dec-to-Jan range). The "1 Tag pro Woche" (weekly-recurring) type was empty for this
club, so there's no confirmed example of how a populated recurring entry renders -
`expandAbsences` best-effort-detects a German weekday name/abbreviation in the
reason text and expands by that; if none is found, it imports a single literal
one-off range instead of guessing at a recurrence pattern with zero evidence.

The user has decided this is a standalone tool, not backend-integrated, written in Go,
authenticating to SpielerPlus with a manually-captured browser session cookie, using a
fixed SpielerPlus-role → Teamverwaltung-role mapping table, and tracking its own
import state locally instead of extending the Teamverwaltung schema.

## Goals / Non-Goals

**Goals:**
- Re-runnable, dry-run-capable import of members, events, attendance, and absences
  (including historical/past-dated ones) from one SpielerPlus team into one
  Teamverwaltung team.
- Imported members can complete Teamverwaltung's existing "forgot password" flow on
  first login, without going through self-registration/email verification.
- No changes to backend product code, OpenAPI contract, or DB schema.

**Non-Goals:**
- No ongoing/continuous sync between SpielerPlus and Teamverwaltung — this is a
  one-time (or few-time, while iterating) cutover tool, not a background job.
- No UI in Teamverwaltung for running or configuring the import.
- No attempt to also *write back* to SpielerPlus (e.g. via the known
  `ajax-participation-form` endpoint) — read-only against SpielerPlus.
- No general-purpose SpielerPlus API client library — only what this import needs.

## Decisions

**Standalone Go module under `tools/spielerplus-import/`.** Kept out of
`backend/go.mod` and `.github/workflows/ci.yml` deliberately: it depends on scraping
an external, undocumented site with credentials that don't belong in CI, and its
correctness isn't part of the product's normal build/test/deploy gates. `go build`/`go
vet`/unit tests for this tool are run manually, not as a CI gate (see tasks.md
Verification).

**Auth via a captured browser session cookie, not stored credentials.** The operator
logs into SpielerPlus in their own browser and passes the session cookie via env var
(`SPIELERPLUS_SESSION_COOKIE`). This avoids persisting a SpielerPlus password anywhere
in the tool's config/state, at the cost of the operator having to refresh the cookie
if it expires mid-import (acceptable for a low-frequency, operator-driven tool).
Requests need a browser-like `User-Agent` — SpielerPlus 403s the default `requests`
(and presumably Go `net/http`) UA per the community projects' notes.

**Direct Postgres writes, bypassing the backend HTTP API/services.** There's no bulk
endpoint, and two things the import needs are outside what the app-facing services
support at all: (a) creating a `users` row that's pre-verified with no real password
yet (self-registration always starts unverified), and (b) inserting historical
`attendance`/`absences` rows with real past dates and — for attendance — an
`at` timestamp that isn't `now()`. The tool therefore talks to Postgres directly via
`pgx`, and reimplements the invariants those services would otherwise enforce:
- `users`: non-empty but unusable placeholder `password_hash` (e.g. a bcrypt hash of a
  random UUID) so `ForgotPassword` (`backend/internal/auth/service.go:419`) doesn't
  no-op it as "OIDC-only"; `email_verified_at` set at insert time so the retention job
  (`backend/internal/jobs/retention.go:109`) doesn't purge it before 7 days pass.
- `attendance.status` restricted to the same enum the DB CHECK constraint expects
  (`yes|no|maybe|pending|not_nominated`); SpielerPlus's three states plus "no response"
  map onto four of those (`not_nominated` is never produced by this import).
- `absences`: `to_date >= from_date`, span `<= 1095` days, and no overlapping absence
  per user — checked by the tool before insert (matching what
  `backend/internal/absences/repository.go:218`'s `userHasOverlappingAbsence` does at
  the app layer), reporting and skipping violations rather than aborting the whole run.

**Idempotency via a local state file, not a schema change.** The user explicitly
chose not to add external-ID columns to the backend schema. Instead:
- `users` are naturally idempotent on the unique `email` column — no extra state
  needed.
- `attendance` is naturally idempotent on the existing `UNIQUE(event_id, user_id)`
  constraint — re-import upserts.
- `events` and `absences` have no natural external key, so the tool persists a local
  JSON state file (`spielerplus_id -> teamverwaltung_uuid`, per entity type) next to
  wherever it's run, read on startup and updated after each successful write. This
  file is operator-local (not committed, not part of the DB) and is the only thing
  that makes a second run against the same SpielerPlus data safe.

**Fixed role-mapping table, not automatic inference.** SpielerPlus role names (e.g.
Trainer/Co-Trainer/Spieler) are club-specific text, and Teamverwaltung roles are
per-team custom rows created by the club through the normal UI. The tool takes a small
config file mapping SpielerPlus role name → an existing Teamverwaltung role name in the
target team; unmapped SpielerPlus roles fail the run loudly (not silently defaulted)
so the operator fixes the mapping instead of getting a wrong permission level.

**Recurring weekly absences get expanded to concrete date ranges at import time.**
SpielerPlus supports a "fixed weekday" recurring absence; Teamverwaltung's `absences`
table only has concrete `from_date`/`to_date`. The importer expands each recurring
absence into the set of concrete past (and up to the import date) ranges it actually
covers, rather than inventing a recurrence concept in Teamverwaltung.

**Absences and member/role scraping have no existing reference and are reverse-engineered
during implementation.** Login and events/attendance endpoints are already known from
community projects (see proposal.md/Impact). The absences and member-list pages are
not covered by any of them, so their URLs/selectors are determined by inspecting the
real SpielerPlus account during implementation (with the operator's help if needed),
not assumed up front.

**Request throttling and active-team confirmation, added after initial review.**
Two operational gaps surfaced once the tool was otherwise complete: nothing kept a
full run's many requests (one per member's profile, one per event's attendance) from
firing back-to-back, and nothing checked that the SpielerPlus session's currently
*active* team (there is no team id in any URL this tool calls - SpielerPlus scopes
every page by a session-level "active team" instead) was actually the one intended,
which matters for any account that manages more than one team. Both are now handled
before any data is written: `spielerplus.Client` enforces a configurable minimum gap
between requests (`SPIELERPLUS_REQUEST_DELAY`, default 500ms), and `main.go` fetches
the active team's display name (confirmed markup: the sidebar's "Team wechseln" nav
card) and requires it be confirmed - either interactively (`y`/`yes` on stdin) or
against `SPIELERPLUS_EXPECTED_TEAM_NAME` for repeat/non-interactive runs - before
proceeding.

**Finances: three HAR captures (one truncated, one clean, one for the previously
unconfirmed penalties page) confirmed the cashbox ledger, membership dues, and
penalties.** `GET /cashbox` (paginated via a standard `<ul class="pagination">`,
`?page=N&per-page=25`) lists general income/expense transactions with the same
`.list-item[data-key]` markup already confirmed elsewhere, amount as German-locale
"X,XX €" with a leading "-" for an expense - maps directly onto `transactions`.
`GET /punishment-catalog/index` and `GET /punishments/index` (the latter initially
captured empty for this club, then re-captured with real assigned punishments)
confirmed the penalty catalog and assignment list respectively - maps onto
`penalties`/`penalty_assignments`, with one caveat: **SpielerPlus identifies an
assigned punishment's member by display name only, with no id or profile link
anywhere on either the list or its detail view** - every other entity this tool
imports carries a real SpielerPlus user id to join against, but penalty
assignments don't, so matching against the imported roster is a best-effort exact
match on `Member.Name`, and an unmatched name is skipped and logged rather than
guessed.

**Membership dues originally had no natural mapping onto `contributions`; a later
backend migration removed the mismatch instead of the importer having to work
around it.** `GET /cashbox/dues` renders a matrix - one row per member, one
column per club-defined, freely-named due/installment (e.g. "Teamkasse1",
"Fahrtgeld1") - with a paid/unpaid toggle per cell and no date or month anywhere
on the page. `contributions` originally required exactly one row per member per
*calendar month* (`UNIQUE(team_id, user_id, month)`), which a club with several
simultaneous due columns would collide against; the first version of this
importer worked around that by spreading a member's columns across synthetic,
made-up consecutive months. Once `backend`'s `flexible-membership-fees` change
(migration `00018_flexible_membership_fees`) landed - dropping `month`/`status`
entirely in favor of a free-text `name`, an optional real `due_date`, and paid
status derived from linked `transactions` rows - that workaround was removed:
each SpielerPlus due column now becomes its own `contributions` row directly
(`name` = the column label, `due_date` left unset since SpielerPlus gives none),
no month-juggling needed. The trade-off moved rather than disappeared, though:
`contributions` lost its natural `UNIQUE(team_id, user_id, month)` idempotency
key along with `month` itself, so dues now need the same local state-file
tracking as events/absences/transactions/the penalty catalog (see
`mapping.State.Dues`) - previously the only entity in this importer that didn't.

**Paid/unpaid state for dues and penalty assignments is deliberately not
imported.** The same `flexible-membership-fees` migration (and its
`penalty_assignment_linked_payment` migration for penalties) replaced both
`contributions.status` and `penalty_assignments.paid` with a derived value: a fee
or fine counts as paid to the extent that income `transactions` rows are linked
to it via `transactions.contribution_id`/`penalty_assignment_id`. This importer
already books the cashbox ledger as plain `transactions`, so linking the right
one to the right due/penalty was considered - and rejected: the only signal
available is matching a transaction's *title* text against a due/penalty's label
and member name (e.g. a ledger entry titled "Beiträge: <Name> (<Column>)"), which
is a heuristic, not a confirmed guarantee, for financial data where a wrong link
would misattribute real money. Every imported due/penalty is therefore left
unlinked (open/unpaid in Teamverwaltung) regardless of its SpielerPlus paid
state; `Summary.DuesPaidNotLinked`/`PenaltiesPaidNotLinked` count how many were
actually paid on SpielerPlus, so the run summary tells a treasurer how many to
reconcile by hand afterward via Teamverwaltung's own payment-linking UI.

**Event location, found missing during live testing, is on the event's own detail
page, not the list.** A second, targeted HAR capture of a live event detail page
(`GET /training/view?id=...`) confirmed the events list page never had a location
field to begin with (the original capture's "no location field observed" note was
right, just not resolved yet) - it renders as a single `.info-area` block labeled
"Adresse" only on that per-event page. `FetchEvents` now fetches each event's own
detail page as a separate request (same accepted N+1 cost as the member-email
fetch) and sets `Location` from it; a fetch/parse failure there is logged and the
event is still imported, just without a location, rather than failing the event.

**Member photos: found on the roster page directly (no extra request needed), but
uploading one is a separate, optional concern from scraping it.** The `/team`
roster page's own `.user-icon img` already carries each member's photo URL, unlike
email/birthday which need a separate profile-page fetch - confirmed from the same
HAR capture used for the roster/role markup. SpielerPlus falls back to a generic
`default.svg` silhouette for a member with no custom photo, matched by substring
and treated as "no photo" rather than imported. Actually uploading the photo bytes
requires write access to the same S3-compatible object store the backend uses
(`backend/internal/storage`) - since this tool is a separate Go module and Go's
`internal/` import rule wouldn't allow reusing that package directly regardless, a
small write-only client (`storage/`, `Put` only) was added instead, using the same
`S3_*` env var names/semantics as the backend so an operator can point both at the
same bucket. Deliberately left out of scope: resizing (SpielerPlus's photo is
already a pre-sized 200x200 rendition, so the backend's own resize-to-800x800 step
would be a no-op) and re-encoding to a fixed format (the backend always converts to
JPEG on its own upload path, but nothing downstream requires that - the object
store happily serves either JPEG or PNG with its real content type, and browsers
render both). Photo import is entirely optional (skipped, not failed, when
`S3_ENDPOINT`/`S3_BUCKET` aren't set) and only ever attempted for a newly created
user, consistent with birthday's "existing account is left alone" rule.

**Cross-team events (`event_teams`) turned an otherwise-cosmetic backend change into
a silent-data-loss bug for this importer, caught by re-reading `main` rather than by
any test.** Migration `00035_event_teams` (developed on a separate, later-merged
branch) relaxed every event read/RSVP path from `events.team_id = $N` to an `EXISTS`
join against a new `event_teams (event_id, team_id)` table, so a normal single-team
event still needs exactly one row there - its own team - alongside the `events` row
itself. `db.InsertEvent` previously only wrote `events`; after this migration that
would have imported every event into a database state where it exists but is
invisible to the very team it was imported for, with the local state file already
marking it "done" so a re-run would never retry it either. `InsertEvent` now writes
both rows inside a single transaction, so a mid-write failure can't produce that
half-written, permanently-invisible state - the whole insert rolls back and the
event is retried on the next run instead.

**Multi-day events (`events.end_date`, migration `00025_event_multi_day`) turned a
previously-discarded piece of real data into an importable one.** The `-:-`
placeholder fix (see above) already established that a live SpielerPlus account
renders a trailing date on a multi-day event's end time (`"17:00 am 17.11."`); at
the time, `Event` had nowhere to put that second date, so `parseHM` simply discarded
it and every imported event stayed single-day. Now that Teamverwaltung has an
`end_date` column, `trailingDate` (new) extracts that trailing "DD.MM" and resolves
it via the same closest-year `resolveDate` logic already used for the row's own
date, anchored to the start day rather than a possibly-distant reference - a
same-day result (or a resolution failure) leaves `Event.EndDate` unset, so only a
genuinely later end day is ever imported as multi-day.

**Live run against a real account (December 2026) changed several decisions.**
The first full run against a live SpielerPlus team (dry run, then a real run into
team-manager-test) surfaced the following, each now reflected in the spec delta:

- *Finances moved to an API.* SpielerPlus replaced the server-rendered `/cashbox`,
  `/cashbox/dues`, `/punishment-catalog/index` and `/punishments/index` pages with a
  Nuxt app (`/nu/teamfund`) backed by a JSON:API REST service
  (`teamplus-main.service.spielerplus.de/api/v1/teams/{team}/teamfund/...`). The old
  HTML parsers found nothing, so they were removed and the importer now reads that
  API with GET requests only. Auth is a 10-minute bearer JWT minted via
  `GET /auth/refresh-token` from the normal session; `{team}` comes from
  `GET /api/user/meta`. `POST .../teamfund/ledger` is the ledger-*creation*
  onboarding call and is deliberately never used.
- *Paid status is carried over after all.* The API exposes each payment's
  allocations (`source_type` `due_member`/`punishment`), which removes the reason for
  the earlier "never link, report instead" decision: matching is no longer a guess
  from title text but SpielerPlus's own record. Payments are linked via
  `transactions.contribution_id`/`penalty_assignment_id`; a payment allocated to
  several dues is split per allocation because a Teamverwaltung transaction links to
  at most one target. Verified on the live run: the imported ledger's balance equals
  SpielerPlus's to the cent, and paid/open counts match.
- *Members are joined by name for finances.* The API's member ids are unrelated to
  the roster's `/user/view?id=` ids, so finance records join by name (exact, then
  normalized, then SpielerPlus's "original name"). Records of members who already
  left the team are kept as unlinked transactions, with the name in the title.
- *Session cookies rotate.* Every token mint rotates `_identity_token`/
  `_identity_refresh_token`. Go's standard cookie jar keys host-only cookies (how a
  captured header must be seeded) separately from `Domain=.spielerplus.de` ones (how
  rotations arrive) and would send both, stale first. The client therefore uses a
  small name-keyed jar, and `SPIELERPLUS_SESSION_COOKIE_FILE` both reads the session
  from a file and persists rotations back to it, so a real run after a dry run still
  has a valid refresh token.
- *A login proxy replaces copying cookies out of DevTools.* `loginproxy/` runs as a
  second, credential-less container in the debug Pod behind a LAN-only ingress. It
  writes the cookie to a tmpfs file and saves page captures for selector checks,
  never request bodies or headers.
- *Multi-day events can end earlier in the day than they start.* Teamverwaltung's
  `start_time`/`end_time` apply to every day of a multi-day event, and
  `events_end_after_start_time` rejects end <= start even with `end_date` set. A
  "Fri 20:00 - Sun 17:00" training camp aborted the first real run (a dry run cannot
  catch CHECK violations). The importer now drops such an end time and logs it; the
  underlying limitation is tracked as its own change in the app.
- *Absence formats.* The recurring tab renders "Samstags (DD.MM.YY - DD.MM.YY)" with
  the weekday in the date text, not the reason, and open-ended absences render as
  "ab DD.MM.YY". Both are parsed now; recurring absences are expanded over their whole
  range (previously cut off at "now", silently dropping planned future occurrences),
  and open-ended ones get a one-year span because `absences.to_date` is required.
- *Gaps on existing accounts are filled.* Accounts created by an earlier importer
  version had no birthday/photo. Existing accounts now get a missing birthday or
  photo filled in; a value already present is never overwritten.

## Risks / Trade-offs

- **Scraping fragility**: SpielerPlus can change its markup at any time and silently
  break parsing (same risk the reference community projects call out). Mitigated by
  keeping HTML parsing isolated behind a small interface with fixture-based unit tests,
  so breakage is caught by re-running tests against a freshly captured page rather than
  discovered mid-import.
- **Bypassing app-layer validation**: writing directly to Postgres means bugs in the
  tool's re-implemented invariants (enum values, absence overlap/span) could corrupt
  data in ways the backend would normally reject. Mitigated by dry-run-first and by
  testing against a disposable/staging database before any production run.
- **Session cookie expiry**: a long-running import (many teams/seasons) may outlive the
  captured cookie. The tool fails fast with a clear "re-authenticate" error on a 401/
  redirect-to-login rather than silently importing partial/empty data.
- **ToS considerations**: scraping a third-party site outside its documented API may be
  against SpielerPlus's terms of service. This is the club's own account and data, same
  as the precedent community projects; flagged here, not blocking implementation.
- **Schema dependency on `main`'s current migration state**: this importer's `db/`
  package targets the schema shape *after* several migrations developed on separate
  branches and merged into `main` over time -
  `00018_flexible_membership_fees`/`00020_penalty_assignment_linked_payment`
  (`contributions.name`/`due_date`, no `month`/`status`; `penalty_assignments` with
  no `paid` column), `00022_contribution_archive_description`/`00024_transaction_note`
  (the provenance-note columns), `00025_event_multi_day` (`events.end_date`), and
  `00035_event_teams` (the `event_teams` table - see above). Running this importer
  against a database missing any of these fails loudly (an unknown column, or a
  foreign-key/not-null violation on `event_teams`) rather than silently writing to
  the wrong shape - acceptable since the importer is meant to track `main`, but
  worth calling out since none of these were developed alongside this importer
  itself and a database lagging behind `main` will break it.
