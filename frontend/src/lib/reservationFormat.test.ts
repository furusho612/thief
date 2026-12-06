import { describe, expect, it } from 'vitest';
import {
  formatReservationAmount,
  formatReservationDateTime,
  formatReservationPercent,
} from './reservationFormat';

describe('formatReservationPercent', () => {
  it('小数 1 桁のパーセントにする', () => {
    expect(formatReservationPercent(62.5)).toBe('62.5%');
    expect(formatReservationPercent(0)).toBe('0.0%');
    expect(formatReservationPercent(100)).toBe('100.0%');
  });

  it('負値は符号を保つ', () => {
    expect(formatReservationPercent(-1.5)).toBe('-1.5%');
  });

  it('NaN は - にする', () => {
    expect(formatReservationPercent(Number.NaN)).toBe('-');
    expect(formatReservationPercent(Number.POSITIVE_INFINITY)).toBe('-');
  });
});

describe('formatReservationAmount', () => {
  it('小数 2 桁の桁区切りにする', () => {
    expect(formatReservationAmount(12.5)).toBe('12.50');
    expect(formatReservationAmount(0)).toBe('0.00');
  });

  it('負値は符号を保つ', () => {
    expect(formatReservationAmount(-12.5)).toBe('-12.50');
  });

  it('空文字と解釈できない値は - にする', () => {
    expect(formatReservationAmount('')).toBe('-');
    expect(formatReservationAmount('   ')).toBe('-');
    expect(formatReservationAmount('abc')).toBe('-');
    expect(formatReservationAmount(Number.NaN)).toBe('-');
  });
});

describe('formatReservationDateTime', () => {
  it('日時をローカル時刻の文字列にする', () => {
    const iso = '2026-12-06T01:02:03Z';
    expect(formatReservationDateTime(iso)).toBe(new Date(iso).toLocaleString());
  });

  it('空文字と解釈できない値は - にする', () => {
    expect(formatReservationDateTime('')).toBe('-');
    expect(formatReservationDateTime('not-a-date')).toBe('-');
  });
});
