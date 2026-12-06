// 日付範囲の生成とプリセットの適用。CostExplorerPanel と ReservationPanel が共有する。
// 日付は UTC 基準で扱う。endOffsetDays は終了日を UTC の当日から何日前にするか
// (Reservations は Savings Plans の API が現在日より前の日付を要求するため 1 を渡す)。
export interface DateRange {
  start: string;
  end: string;
}

/** UTC の日付を <input type="date"> が受け取る YYYY-MM-DD にする。 */
export function toDateInputValue(date: Date): string {
  return date.toISOString().slice(0, 10);
}

/** 終了日から days 日前を開始日にする範囲を返す。日付は UTC で加減算する。 */
export function applyDatePreset(
  days: number,
  endOffsetDays = 0,
  now: Date = new Date(),
): DateRange {
  const end = new Date(now);
  end.setUTCDate(end.getUTCDate() - endOffsetDays);
  const start = new Date(end);
  start.setUTCDate(start.getUTCDate() - days);
  return { start: toDateInputValue(start), end: toDateInputValue(end) };
}

/** 既定の期間 (直近 spanDays 日) を返す。 */
export function defaultDateRange(
  endOffsetDays = 0,
  spanDays = 30,
  now: Date = new Date(),
): DateRange {
  return applyDatePreset(spanDays, endOffsetDays, now);
}
