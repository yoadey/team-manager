## Purpose

A standalone, re-runnable command-line tool that imports a club's members, events,
attendance, and planned absences out of SpielerPlus into Teamverwaltung ahead of real
user logins, so migrating clubs don't lose their history.

## ADDED Requirements

### Requirement: Pre-created accounts usable via forgot-password
Each imported SpielerPlus member with an email not already present in `users` MUST get
a new `users` row that is immediately usable through the existing forgot-password flow,
without requiring self-registration or email verification.

#### Scenario: New member becomes login-ready
- **WHEN** the tool imports a SpielerPlus member whose email has no existing
  Teamverwaltung account
- **THEN** a `users` row is created with `email_verified_at` already set and a
  non-empty `password_hash`
- **AND** that person can complete `POST /auth/forgot-password` for that email and log
  in afterwards

#### Scenario: Existing account is left alone
- **WHEN** the tool imports a SpielerPlus member whose email already has a
  Teamverwaltung `users` row
- **THEN** no new user is created and none of the existing row's values is
  overwritten
- **AND** only a birthday that is still empty is filled in from SpielerPlus

### Requirement: Re-running the import does not duplicate data
Running the tool again against the same SpielerPlus data and the same Teamverwaltung
database MUST NOT create duplicate users, memberships, events, attendance, or
absences.

#### Scenario: Second run after a successful first run
- **WHEN** the tool is run twice in a row against unchanged SpielerPlus data
- **THEN** the second run creates zero new `users`, `memberships`, `events`, or
  `absences` rows for records already imported by the first run
- **AND** `attendance` rows are updated in place rather than duplicated

### Requirement: Dry-run makes no database writes
The tool MUST support a mode that performs the full read/scrape and mapping pipeline
and reports what it would write, without writing to the database.

#### Scenario: Dry-run reports without persisting
- **WHEN** the tool is run with `--dry-run`
- **THEN** it prints a summary of records it would create/update/skip
- **AND** no row in the target database is created, updated, or deleted as a result

### Requirement: Invalid absences are skipped, not fatal
An imported absence that would violate Teamverwaltung's absence constraints (end date
before start date, span over 1095 days, or overlapping an existing absence for that
member) MUST be skipped and reported, without aborting the rest of the run.

#### Scenario: Overlapping historical absence
- **WHEN** an imported absence's date range overlaps an absence already recorded for
  that member
- **THEN** the tool skips creating that absence, logs it in the run summary, and
  continues importing the remaining records

### Requirement: Unmapped SpielerPlus roles fail loudly
A SpielerPlus role with no corresponding entry in the configured role-mapping table
MUST cause the run to fail with an error naming the unmapped role, rather than
importing the affected member with a default or guessed role.

#### Scenario: Role mapping is missing an entry
- **WHEN** a SpielerPlus member has a role that is not present in the role-mapping
  configuration
- **THEN** the tool exits with a non-zero status and an error naming that role
- **AND** no partial import for that run is left half-committed to the database

### Requirement: Requests to SpielerPlus are throttled
The tool MUST enforce a minimum, configurable gap between requests it makes to
SpielerPlus, so a full run's many per-member and per-event requests cannot fire back
to back.

#### Scenario: Default throttling applies
- **WHEN** the tool runs without `SPIELERPLUS_REQUEST_DELAY` set
- **THEN** consecutive requests to SpielerPlus are spaced at least 500ms apart

#### Scenario: Throttling is configurable
- **WHEN** `SPIELERPLUS_REQUEST_DELAY` is set to a valid Go duration
- **THEN** consecutive requests are spaced at least that duration apart

### Requirement: The active SpielerPlus team is confirmed before writing anything
Since SpielerPlus scopes every page the tool reads by a session-level "active team"
with no team id in the URL to cross-check, the tool MUST determine that team's name
and have it confirmed - interactively or via configuration - before any database
write occurs.

#### Scenario: Interactive confirmation accepted
- **WHEN** the tool runs without `SPIELERPLUS_EXPECTED_TEAM_NAME` set and the operator
  answers "y" or "yes" to the printed confirmation prompt
- **THEN** the run proceeds

#### Scenario: Interactive confirmation declined
- **WHEN** the tool runs without `SPIELERPLUS_EXPECTED_TEAM_NAME` set and the operator
  answers anything other than "y"/"yes" (including no input)
- **THEN** the run aborts before any database write, with no partial import committed

#### Scenario: Non-interactive confirmation via configuration
- **WHEN** `SPIELERPLUS_EXPECTED_TEAM_NAME` is set and matches the detected active
  team's name
- **THEN** the run proceeds without prompting

#### Scenario: Non-interactive mismatch aborts
- **WHEN** `SPIELERPLUS_EXPECTED_TEAM_NAME` is set and does not match the detected
  active team's name
- **THEN** the run aborts before any database write, with an error naming both the
  expected and detected team

### Requirement: Finances are read from SpielerPlus's teamfund API, read-only
SpielerPlus serves its cashbox through a JSON REST API (the "teamfund" app) rather
than server-rendered pages. The tool MUST read the ledger, dues, penalty catalog and
punishments from that API using only GET requests, authenticating with a
short-lived token minted from the captured session, and MUST NOT call any endpoint
that creates or changes SpielerPlus data.

#### Scenario: The API token expires mid-run
- **WHEN** the teamfund API answers a request with 401
- **THEN** the tool mints a fresh token from the session once and retries the
  request
- **AND** a second 401 aborts the finance import with a "capture a fresh session"
  error

#### Scenario: SpielerPlus rotates session cookies
- **WHEN** minting a token rotates the session's cookies and the session was read
  from a cookie file
- **THEN** the rotated cookies replace the old ones in the tool's own requests and
  are written back to that file

### Requirement: Cashbox transactions are imported as Teamverwaltung transactions
The tool MUST import the team's SpielerPlus ledger into Teamverwaltung's
`transactions`, preserving title, booking date, amount, and direction. An entry
that was reversed, and its reversal, MUST NOT be imported (the pair nets to zero).
For an entry booked for a member, the member's name MUST be kept in the title,
since `transactions` has no member column.

#### Scenario: A withdrawal is imported
- **WHEN** the ledger contains a withdrawal
- **THEN** a `transactions` row is created with `type = 'expense'` and a positive
  `amount`

#### Scenario: A deposit is imported
- **WHEN** the ledger contains a deposit
- **THEN** a `transactions` row is created with `type = 'income'`

#### Scenario: A reversed entry is skipped
- **WHEN** a ledger entry is marked reversed, or is itself the reversal of another
- **THEN** no `transactions` row is created for it and the skip is reported

### Requirement: Membership dues are imported one row per due and member
The tool MUST import each SpielerPlus due as one `contributions` row per member
listed on it (name, amount, due date and archive flag taken from the due). Members
exempted from a due MUST NOT get a row. The tool MUST track imported dues in its
local idempotency state, since `contributions` has no natural unique key.

#### Scenario: A due with several members
- **WHEN** a due lists several members with status paid or open
- **THEN** each of them gets their own `contributions` row for that due

#### Scenario: An exempted member
- **WHEN** a member is exempted from a due
- **THEN** no `contributions` row is created for them and the summary counts it

#### Scenario: Re-running the import does not duplicate a due
- **WHEN** the tool is run twice against unchanged SpielerPlus dues data
- **THEN** the second run creates no additional `contributions` rows

### Requirement: Paid status for dues and penalties is carried over
Teamverwaltung derives paid status from linked income transactions. The tool MUST
link every imported payment that SpielerPlus allocated to a due or punishment to
the matching imported `contributions`/`penalty_assignments` row, splitting a
payment with several allocations, and MUST report anything paid on SpielerPlus
that it could not link.

#### Scenario: A due paid on SpielerPlus
- **WHEN** a ledger payment is allocated to a member's due
- **THEN** the imported transaction's `contribution_id` points at that member's
  imported contribution, so it shows as paid in Teamverwaltung

#### Scenario: One payment covering several dues
- **WHEN** a single payment is allocated to more than one due
- **THEN** one transaction per allocation is created, each linked to its own
  contribution, plus an unlinked remainder if the allocations do not cover the
  whole payment, and their amounts add up to the original payment

#### Scenario: A due marked paid without a ledger entry
- **WHEN** a due is paid on SpielerPlus but no imported payment covers it
- **THEN** its contribution is left open and the run summary counts it

### Requirement: Finance records are matched to members by name
The teamfund API uses its own member ids, unrelated to the roster's. A due,
punishment or payment MUST be matched to the imported roster by member name
(exact first, then ignoring case and repeated whitespace, then SpielerPlus's
"original name"); a record whose member matches no imported member MUST be skipped
and reported, never imported against a guessed member.

#### Scenario: A name matches an imported member
- **WHEN** a due's member name equals an imported member's name
- **THEN** the contribution is created for that member

#### Scenario: A name matches no imported member
- **WHEN** a punishment's member name matches no imported member
- **THEN** the tool skips it, reports it in the run summary, and continues

### Requirement: Only money-valued penalties are imported
Teamverwaltung's penalties carry a money amount. Catalog entries and punishments
that are material (e.g. "a cake") or have no fixed amount MUST NOT be imported as
penalties, and MUST be reported.

#### Scenario: A material catalog entry
- **WHEN** a catalog entry is of type material
- **THEN** no `penalties` row is created for it and the skip is reported

### Requirement: Event location is imported from the event's own detail page
An event's location is not present on the events list page. The tool MUST fetch
each event's own detail page to import its location, and MUST NOT fail an
event's import solely because its location could not be fetched or parsed.

#### Scenario: An event has a location set
- **WHEN** an event's detail page shows an address
- **THEN** the imported `events` row's location is set to that address

#### Scenario: An event's location fetch fails
- **WHEN** fetching or parsing an event's detail page fails
- **THEN** the event is still imported, without a location, and the failure is
  logged

### Requirement: Every imported event is visible to its own team
Since Teamverwaltung determines an event's visibility via `event_teams` rather than
`events.team_id` alone, the tool MUST create a matching `event_teams` row for every
event it imports, and MUST NOT leave an `events` row committed without one.

#### Scenario: An event is imported
- **WHEN** the tool inserts a new `events` row for the target team
- **THEN** a corresponding `event_teams` row for that event and team is created in
  the same operation

#### Scenario: The event_teams write fails
- **WHEN** the `events` row was inserted but its `event_teams` row fails to insert
- **THEN** neither row is committed, and the event is retried on the next run
  rather than being recorded as already imported

### Requirement: A multi-day event's end date is imported
When an event's end time carries a date later than its start date, the tool MUST
import that as the event's end date, so a multi-day event renders as such in
Teamverwaltung rather than collapsing onto a single day.

#### Scenario: An event spans multiple days
- **WHEN** an event's end time is on a later calendar day than its start date
- **THEN** the imported `events` row's end date is set to that later day

#### Scenario: A multi-day event ends earlier in the day than it starts
- **WHEN** a multi-day event's end time-of-day is not after its start time-of-day
  (e.g. Friday 20:00 to Sunday 17:00)
- **THEN** the event is imported with its start time and end date but without an
  end time, the change is logged, and the run continues

#### Scenario: An event's end time has no distinct later date
- **WHEN** an event's end time carries no date, or one that is not later than its
  start date
- **THEN** the imported `events` row's end date is left unset

### Requirement: Member photos fill missing photos when configured
When object-store configuration is provided, the tool MUST upload a member's
SpielerPlus profile photo, for a newly created user or an existing one with no
photo yet, to the same object store Teamverwaltung's backend uses, under the same
key convention, and point that user's `photo_object_key` at it.

#### Scenario: A newly created member has a photo
- **WHEN** object-store configuration is present and a newly created member has
  a custom photo on SpielerPlus
- **THEN** the photo is uploaded to the object store and the user's
  `photo_object_key` is set to point at it

#### Scenario: Object-store configuration is absent
- **WHEN** the tool runs without object-store configuration
- **THEN** no photo is fetched or uploaded for any member, and the run completes
  normally

#### Scenario: A member has no custom photo
- **WHEN** a member's SpielerPlus profile shows the generic placeholder photo
- **THEN** no photo is uploaded for that member

#### Scenario: An existing photo is not replaced
- **WHEN** an imported member's existing Teamverwaltung account already has a photo
- **THEN** that photo is left unchanged, even if object-store configuration is
  present and the SpielerPlus profile has a photo

#### Scenario: An existing account without a photo
- **WHEN** an imported member's existing account has no photo and the SpielerPlus
  profile has one
- **THEN** the SpielerPlus photo is uploaded and set for that account

#### Scenario: A photo fetch, validation, or upload failure is not fatal
- **WHEN** fetching, validating, or uploading a member's photo fails
- **THEN** the tool skips that member's photo, logs it in the run summary, and
  continues importing the remaining records

### Requirement: Absence date formats seen on live accounts are understood
Besides "DD.MM - DD.MM.YY", the tool MUST understand a weekly-recurring absence's
"Weekday (DD.MM.YY - DD.MM.YY)" and an open-ended "ab DD.MM.YY" absence. A
recurring absence MUST be expanded over its whole range, including future
occurrences. An open-ended absence MUST be imported with an end one year after its
start (Teamverwaltung requires an end date), and logged.

#### Scenario: A weekly-recurring absence
- **WHEN** an absence reads "Samstags (11.10.26 - 07.02.27)"
- **THEN** one single-day absence is imported for every Saturday in that range

#### Scenario: An open-ended absence
- **WHEN** an absence reads "ab 01.03.27"
- **THEN** it is imported from 01.03.2027 to 01.03.2028 and the assumption is logged

### Requirement: A login helper captures the session without handling secrets
The tool MAY be accompanied by a LAN-only login proxy in front of SpielerPlus. That
proxy MUST store the logged-in session cookie only in a private file on
memory-backed storage, MUST NOT store or log request bodies (they carry the
password), headers, or the cookie value, and MUST NOT have access to the database
or object-store credentials.

#### Scenario: Operator logs in through the proxy
- **WHEN** the operator logs into SpielerPlus through the proxy and a logged-in
  page loads
- **THEN** the session cookie is written to the cookie file, and the proxy's status
  page reports only that a session was captured
