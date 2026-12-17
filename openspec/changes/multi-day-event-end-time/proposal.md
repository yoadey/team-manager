## Why

A multi-day event cannot end earlier in the day than it starts. A training camp
from Friday 20:00 to Sunday 17:00 is rejected with "endTime: must be after
startTime", although that is the most common shape of a multi-day event.

The rule predates multi-day events: `events_end_after_start_time`
(`backend/internal/db/migrations/00001_init.sql`) requires
`end_time > start_time` for every row, and `validateEventTimeFields`
(`backend/internal/events/handler.go`) and the event form
(`frontend/src/features/events/components/eventFormSchema.ts`) mirror it. When
`multiDayEndDate` was added (migration `00025_event_multi_day`), nobody revisited
it. Yet both calendar exports already read the times as "starts on the first
day, ends on the last day": `backend/internal/calendarfeed/ics.go` and
`frontend/src/features/events/hooks/useCalExportActions.ts` anchor DTEND to
`multiDayEndDate` + `endTime`. So the data model, the validation and the export
disagree, and the only way to store such an event today is to drop its end time.

Found while importing a real club's history from SpielerPlus: the importer
(`tools/spielerplus-import`, PR #139, not on `main` yet) has to drop the end
time of such events to get past the constraint.

## What Changes

- For a multi-day event (`multiDayEndDate` later than `date`), `startTime` is the
  start on the first day and `endTime` the end on the last day, so `endTime`
  may be earlier than or equal to `startTime`. A single-day event keeps
  requiring `endTime > startTime`.
- New migration replaces the `events_end_after_start_time` CHECK with one that
  exempts multi-day rows (`end_date > date`).
- `CreateEvent` validates the pair with the request's own `multiDayEndDate` in
  mind. `UpdateEvent` no longer pre-checks the pair in the handler (it cannot
  know the stored `date`/`end_date` of a partial update) and relies on the
  CHECK, whose violation is already mapped to the same 400.
- The event form only enforces end-after-start for single-day events.
- Event card and event detail show a multi-day event's times with their days
  ("Fr., 15. Nov. 20:00 – So., 17. Nov. 17:00") instead of a bare "20:00–17:00".

## Capabilities

### Modified Capabilities

- `events-scheduling`: multi-day events may end earlier in the day than they
  start; times are read as first-day start / last-day end.

## Impact

- `backend/internal/db/migrations/00038_event_multi_day_end_time.sql` (new)
- `backend/internal/events/handler.go`, `backend/internal/events/repository.go`
  (error text), tests in `backend/internal/events/`
- No API contract change (`openapi.yaml` untouched): the same fields, only
  more value combinations are accepted.
- `frontend/src/features/events/components/eventFormSchema.ts`,
  `frontend/src/components/cards.tsx`,
  `frontend/src/features/events/components/EventDetailSheet.tsx`, a new
  `frontend/src/features/events/timeRange.ts`, tests
- No change to the calendar exports, which already behave this way.
- A rollback (migration Down) has to clear the end time of multi-day events
  that use the new freedom, because the old CHECK would reject them.
