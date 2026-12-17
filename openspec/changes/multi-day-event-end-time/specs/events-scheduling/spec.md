## ADDED Requirements

### Requirement: A multi-day event's times are its first-day start and last-day end
For an event whose `multiDayEndDate` is later than `date`, `startTime` MUST be
treated as the start on `date` and `endTime` as the end on `multiDayEndDate`, so
`endTime` MAY be earlier than or equal to `startTime`. For any other event,
`endTime` MUST be later than `startTime` when both are set.

#### Scenario: Weekend camp ending earlier in the day than it starts
- **WHEN** an organizer creates an event with `date` 2026-11-13,
  `multiDayEndDate` 2026-11-15, `startTime` 20:00 and `endTime` 17:00
- **THEN** the event is created
- **AND** its calendar export runs from 2026-11-13 20:00 to 2026-11-15 17:00

#### Scenario: Single-day event with end before start is rejected
- **WHEN** a create or update request leaves a single-day event with `endTime`
  not later than `startTime`
- **THEN** the request is rejected with a client error and nothing is changed

#### Scenario: Clearing the span of such an event is rejected
- **WHEN** an update clears `multiDayEndDate` on an event whose `endTime` is
  not later than its `startTime`
- **THEN** the request is rejected with a client error and the event is
  unchanged

#### Scenario: Times of a multi-day event are shown with their days
- **WHEN** a multi-day event with start and end times is shown in an event list
  or its detail view
- **THEN** the start time is shown together with the first day and the end time
  together with the last day
