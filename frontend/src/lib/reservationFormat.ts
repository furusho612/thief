// Reservations ビューの表示整形。率は小数 1 桁、金額は小数 2 桁に揃える。
import type { ReservedInstanceRow } from '../types/reservation';
import { reservationExpiry } from './reservationAggregate';

/** 率を小数 1 桁のパーセント表記にする。解釈できない値は -。 */
export function formatReservationPercent(value: number): string {
  if (!Number.isFinite(value)) return '-';
  return `${value.toFixed(1)}%`;
}

/** 金額を小数 2 桁の桁区切り表記にする。空文字と解釈できない値は -。 */
export function formatReservationAmount(value: number | string): string {
  if (typeof value === 'string' && value.trim() === '') return '-';
  const amount = typeof value === 'number' ? value : Number(value);
  if (!Number.isFinite(amount)) return '-';
  return amount.toLocaleString(undefined, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
}

/** 日時をローカル時刻の文字列にする。空文字と解釈できない値は -。 */
export function formatReservationDateTime(value: string): string {
  if (value === '') return '-';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '-';
  return date.toLocaleString();
}

/** 購入済み RI の期限をローカル時刻の文字列にする。 */
export function formatReservationExpiry(row: ReservedInstanceRow): string {
  return formatReservationDateTime(reservationExpiry(row));
}
