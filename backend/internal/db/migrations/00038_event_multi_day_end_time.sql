-- +goose Up

-- A multi-day event's start_time is its start on `date` and its end_time its
-- end on `end_date` -- the reading both calendar exports already use
-- (internal/calendarfeed/ics.go, the frontend's useCalExportActions.ts). So a
-- "Friday 20:00 to Sunday 17:00" camp is valid, and the original
-- end_time > start_time CHECK (00001_init) only applies to single-day rows.
-- end_date = date counts as single-day.
--
-- The new CHECK is strictly weaker than the old one, so every existing row
-- satisfies it; NOT VALID + a separate VALIDATE CONSTRAINT keeps the
-- ACCESS EXCLUSIVE lock short, same pattern as 00025_event_multi_day.
ALTER TABLE events DROP CONSTRAINT IF EXISTS events_end_after_start_time;
ALTER TABLE events ADD CONSTRAINT events_end_after_start_time
    CHECK (start_time IS NULL OR end_time IS NULL OR end_time > start_time
           OR (end_date IS NOT NULL AND end_date > date)) NOT VALID;
ALTER TABLE events VALIDATE CONSTRAINT events_end_after_start_time;

-- +goose Down

-- The old CHECK rejects multi-day rows that use the freedom above; their end
-- time has to go for it to be restorable (their dates are kept).
UPDATE events SET end_time = NULL
 WHERE end_date IS NOT NULL AND end_date > date
   AND start_time IS NOT NULL AND end_time IS NOT NULL AND end_time <= start_time;
ALTER TABLE events DROP CONSTRAINT IF EXISTS events_end_after_start_time;
ALTER TABLE events ADD CONSTRAINT events_end_after_start_time
    CHECK (start_time IS NULL OR end_time IS NULL OR end_time > start_time) NOT VALID;
ALTER TABLE events VALIDATE CONSTRAINT events_end_after_start_time;
