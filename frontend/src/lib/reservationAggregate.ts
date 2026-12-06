// Reservations ビューの集計。コンポーネントはここで作った値の描画だけを担う。
import type {
  ReservationCoverageRow,
  ReservationUtilizationRow,
  ReservedInstanceRow,
  SavingsPlansUtilizationDetailRow,
} from '../types/reservation';
import type { TimeseriesSeries } from './timeseries';

const COVERAGE_SERIES_NAME = 'Coverage';
const UTILIZATION_SERIES_NAME = 'Utilization';

// timePeriod が最も新しい行を返す。timePeriod は ISO8601 の日付 (YYYY-MM-DD) で、
// 解釈できない値は比較の対象にしない。
function latestByTimePeriod<T extends { timePeriod: string }>(rows: readonly T[]): T | undefined {
  let latest: T | undefined;
  let latestTime = -Infinity;
  for (const row of rows) {
    const time = Date.parse(row.timePeriod);
    if (Number.isNaN(time)) continue;
    if (latest === undefined || time >= latestTime) {
      latest = row;
      latestTime = time;
    }
  }
  return latest;
}

/** 最新のカバレッジ率を返す。行が無いときは 0。 */
export function latestCoveragePercentage(rows: readonly ReservationCoverageRow[]): number {
  return latestByTimePeriod(rows)?.coverageHoursPercentage ?? 0;
}

/** 最新の使用率を返す。行が無いときは 0。 */
export function latestUtilizationPercentage(rows: readonly ReservationUtilizationRow[]): number {
  return latestByTimePeriod(rows)?.utilizationPercentage ?? 0;
}

/** カバレッジ率の時系列を 1 系列で返す。 */
export function coverageSeries(rows: readonly ReservationCoverageRow[]): TimeseriesSeries {
  return {
    name: COVERAGE_SERIES_NAME,
    points: rows.map((row) => ({
      t: Date.parse(row.timePeriod),
      v: row.coverageHoursPercentage,
    })),
  };
}

/** 使用率の時系列を 1 系列で返す。 */
export function utilizationSeries(rows: readonly ReservationUtilizationRow[]): TimeseriesSeries {
  return {
    name: UTILIZATION_SERIES_NAME,
    points: rows.map((row) => ({
      t: Date.parse(row.timePeriod),
      v: row.utilizationPercentage,
    })),
  };
}

/** Savings Plans の使用率の行を ARN から引ける Map にする。同じ ARN は後の行で上書きする。 */
export function savingsPlanUtilizationByArn(
  details: readonly SavingsPlansUtilizationDetailRow[],
): ReadonlyMap<string, SavingsPlansUtilizationDetailRow> {
  const byArn = new Map<string, SavingsPlansUtilizationDetailRow>();
  for (const detail of details) {
    byArn.set(detail.arn, detail);
  }
  return byArn;
}

// 期限は API が返す終了日を優先する。EC2 は終了日を返すが、RDS、ElastiCache、
// OpenSearch は返さないため、開始日と予約期間から算出する。
/** 購入済み RI の期限を ISO8601 で返す。算出できないときは空文字。 */
export function reservationExpiry(row: ReservedInstanceRow): string {
  if (row.endTime !== '') return row.endTime;
  const start = Date.parse(row.startTime);
  if (Number.isNaN(start) || row.durationSeconds <= 0) return '';
  return new Date(start + row.durationSeconds * 1000).toISOString();
}
