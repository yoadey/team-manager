import { fmtDate, hhmm } from '@/styles/tokens';
import type { TeamEvent } from './types';

type TimeRangeFields = Pick<TeamEvent, 'date' | 'multiDayEndDate' | 'startTime' | 'endTime'>;

/**
 * Formats an event's start/end times for lists and the detail view.
 *
 * A single-day event keeps the compact "20:00–22:00". A multi-day event's
 * start time belongs to its first day and its end time to its last day
 * (the reading the calendar exports use), so each is shown with its day:
 * "Fr., 13. Nov. 20:00 – So., 15. Nov. 17:00". Without that, a camp from
 * Friday evening to Sunday afternoon would read "20:00–17:00".
 */
export function eventTimeRange(e: TimeRangeFields): string {
  const start = hhmm(e.startTime);
  const end = hhmm(e.endTime);
  if (!e.multiDayEndDate || e.multiDayEndDate <= e.date) {
    return start + '–' + end;
  }
  const from = start ? `${fmtDate(e.date)} ${start}` : fmtDate(e.date);
  const to = end ? `${fmtDate(e.multiDayEndDate)} ${end}` : fmtDate(e.multiDayEndDate);
  return `${from} – ${to}`;
}
