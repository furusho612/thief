import { describe, expect, it } from 'vitest';
import { applyDatePreset, defaultDateRange, toDateInputValue } from './dateRange';

// JST の 2026-12-07 00:05 は UTC の 2026-12-06 15:05。Savings Plans の API は終了日に
// 現在日より前の日付を要求するため、UTC の前日を終了日にできることを固定する。
const NOW = new Date('2026-12-07T00:05:00+09:00');

describe('toDateInputValue', () => {
  it('UTC の日付を YYYY-MM-DD にする', () => {
    expect(toDateInputValue(NOW)).toBe('2026-12-06');
    expect(toDateInputValue(new Date('2026-12-06T23:59:59Z'))).toBe('2026-12-06');
  });
});

describe('defaultDateRange', () => {
  it('オフセット 0 は終了日が UTC の当日になる', () => {
    expect(defaultDateRange(0, 30, NOW)).toEqual({ start: '2026-11-06', end: '2026-12-06' });
  });

  it('オフセット 1 は終了日が UTC の前日になる', () => {
    expect(defaultDateRange(1, 30, NOW)).toEqual({ start: '2026-11-05', end: '2026-12-05' });
  });

  it('月末をまたぐ場合も UTC の前日を返す', () => {
    expect(defaultDateRange(1, 30, new Date('2026-03-01T00:00:00Z')).end).toBe('2026-02-28');
  });

  it('うるう年の 2 月末をまたぐ場合も UTC の前日を返す', () => {
    expect(defaultDateRange(1, 30, new Date('2024-03-01T00:00:00Z')).end).toBe('2024-02-29');
  });

  it('年をまたぐ場合も UTC の前日を返す', () => {
    expect(defaultDateRange(1, 30, new Date('2027-01-01T00:00:00Z')).end).toBe('2026-12-31');
  });
});

describe('applyDatePreset', () => {
  it('オフセット 0 は終了日が UTC の当日になる', () => {
    expect(applyDatePreset(7, 0, NOW)).toEqual({ start: '2026-11-29', end: '2026-12-06' });
  });

  it('オフセット 1 は終了日が UTC の前日になる', () => {
    expect(applyDatePreset(7, 1, NOW)).toEqual({ start: '2026-11-28', end: '2026-12-05' });
  });
});
