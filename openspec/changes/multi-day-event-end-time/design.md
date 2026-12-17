## Context

`events.start_time`/`end_time` are times of day. Since migration 00025 an event
can also carry `end_date`. The CHECK `events_end_after_start_time` from
00001_init still compares the two times on their own, and the API and form copy
that rule. The calendar exports (`calendarfeed/ics.go`,
`useCalExportActions.ts`) already interpret a multi-day event as
`date + startTime` .. `end_date + endTime`.

## Goals / Non-Goals

**Goals:** store and edit a multi-day event whose end time-of-day is not after
its start time-of-day; show its times unambiguously.

**Non-goals:** per-day times for multi-day events (e.g. "daily 09:00-17:00");
changing the export semantics; recurring multi-day events (still rejected).

## Decisions

**Interpretation: first-day start, last-day end.** This is what both exports
already do, and what organizers mean by "Friday 20:00 to Sunday 17:00". The
alternative, per-day times, would need the exports changed and cannot express
the overnight case at all.

**The CHECK becomes**
`start_time IS NULL OR end_time IS NULL OR end_time > start_time OR (end_date IS NOT NULL AND end_date > date)`.
`end_date = date` counts as single-day, so a degenerate span cannot sneak an
inverted time pair in. Every existing row satisfies it (it is strictly weaker
than the old CHECK). It is added `NOT VALID` and validated in the same
migration, the same shape as 00025, which satisfies the migration-safety lint;
since goose runs the migration in one transaction the lock is still held for
the validation scan, which is acceptable for the size of `events`.

**Handler validation.** `CreateEvent` knows `date` and `multiDayEndDate`, so it
validates with them. A partial `UpdateEvent` can change any subset of
`date`/`multiDayEndDate`/`startTime`/`endTime`; only the merged row decides
validity, so the handler stops pre-checking the pair and lets the CHECK decide.
The repository already maps that CHECK's violation to `ErrEndTimeBeforeStartTime`
(400) for both the single-event and series update paths. Series events are never
multi-day, so for them nothing changes.

**Display.** A shared `eventTimeRange()` helper formats single-day events as
before ("20:00–22:00") and multi-day ones with their days. The calendar grid
chips are unchanged (they already mark multi-day events per day).

## Risks / Trade-offs

- **Down migration loses data:** restoring the old CHECK requires clearing
  `end_time` on multi-day rows that use the new freedom. Acceptable for a
  rollback; documented in the migration.
- **Clients with the old form rule** (cached frontend) still block such input
  until reloaded; the server accepts it either way.
