import { describe, it, expect } from 'vitest';
import { fmtDate } from '@/styles/tokens';
import { eventTimeRange } from './timeRange';

const base = { date: '2026-11-13', multiDayEndDate: null, startTime: null, endTime: null };

describe('eventTimeRange', () => {
  it('keeps the compact form for a single-day event', () => {
    expect(eventTimeRange({ ...base, startTime: '18:00', endTime: '20:00' })).toBe('18:00–20:00');
  });

  it('treats a span ending on its start day as single-day', () => {
    expect(eventTimeRange({ ...base, multiDayEndDate: '2026-11-13', startTime: '18:00', endTime: '20:00' })).toBe(
      '18:00–20:00',
    );
  });

  it('shows a multi-day event with the first and last day', () => {
    expect(eventTimeRange({ ...base, multiDayEndDate: '2026-11-15', startTime: '20:00', endTime: '17:00' })).toBe(
      `${fmtDate('2026-11-13')} 20:00 – ${fmtDate('2026-11-15')} 17:00`,
    );
  });

  it('shows only the days for a multi-day event without times', () => {
    expect(eventTimeRange({ ...base, multiDayEndDate: '2026-11-15' })).toBe(
      `${fmtDate('2026-11-13')} – ${fmtDate('2026-11-15')}`,
    );
  });

  it('shows a lone start time with its day', () => {
    expect(eventTimeRange({ ...base, multiDayEndDate: '2026-11-15', startTime: '20:00' })).toBe(
      `${fmtDate('2026-11-13')} 20:00 – ${fmtDate('2026-11-15')}`,
    );
  });
});
