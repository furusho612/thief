// Reservations ビューの集計。コンポーネントはここで作った値の描画だけを担う。
import type {
  ReservationCoverageRow,
  ReservationUtilizationDetailRow,
  ReservationUtilizationRow,
  ReservedInstanceRow,
  SavingsPlanRow,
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

// 名前と 1 始まりの連番を空白でつないだラベルを作る。
function numberedLabel(name: string, sequence: number): string {
  return `${name} #${sequence}`;
}

/**
 * 購入済みの Savings Plans の index (1 始まり) を付けた、一覧の種類の列のラベル。
 * 一覧とグラフで同じ番号を付け、行と棒を対応させる。
 */
export function planTypeLabel(plan: SavingsPlanRow, sequence: number): string {
  return numberedLabel(plan.type, sequence);
}

// 棒のラベルはプランの種類と、空でないインスタンスファミリを空白でつないで連番を付ける。
// ARN は長く x 軸では読めないため使わない。連番は同じ種類とファミリのプランを区別する。
function planCategory(plan: SavingsPlanRow, sequence: number): string {
  const name = [plan.type, plan.ec2InstanceFamily].filter((value) => value !== '').join(' ');
  return numberedLabel(name, sequence);
}

/** 使用率の積み上げ棒グラフの入力。カテゴリと、棒ごとの使用済み・未使用の割合 (%)。 */
export interface UtilizationChartData {
  categories: string[];
  used: number[];
  unused: number[];
}

// 共通ヘルパーへ渡す、棒 1 本分のラベルと使用率。
type UtilizationEntry = {
  label: string;
  utilizationPercentage: number;
};

// 使用率は 0 から 100 に丸める。棒の合計が 100% になるよう、Used と Unused の組で返す。
function utilizationPair(utilizationPercentage: number): { used: number; unused: number } {
  const used = Math.min(100, Math.max(0, utilizationPercentage));
  return { used, unused: 100 - used };
}

// 棒 1 本分のエントリを、カテゴリと Used / Unused の配列へ詰め替える。
function utilizationChartData(entries: readonly UtilizationEntry[]): UtilizationChartData {
  const categories: string[] = [];
  const used: number[] = [];
  const unused: number[] = [];
  for (const entry of entries) {
    const pair = utilizationPair(entry.utilizationPercentage);
    categories.push(entry.label);
    used.push(pair.used);
    unused.push(pair.unused);
  }
  return { categories, used, unused };
}

/**
 * 購入済みの Savings Plans (`plans`) と、ARN を key にした使用率の詳細
 * (`utilizationByArn`) を入力とする、積み上げ棒グラフのデータ。
 */
export function savingsPlansUtilizationChart(
  plans: readonly SavingsPlanRow[],
  utilizationByArn: ReadonlyMap<string, SavingsPlansUtilizationDetailRow>,
): UtilizationChartData {
  const entries: UtilizationEntry[] = [];
  for (const [index, plan] of plans.entries()) {
    const detail = utilizationByArn.get(plan.arn);
    if (detail === undefined) continue;
    entries.push({
      label: planCategory(plan, index + 1),
      utilizationPercentage: detail.utilizationPercentage,
    });
  }
  return utilizationChartData(entries);
}

/**
 * Subscription ID 単位の使用率の詳細 (`rows`) を入力とする、RI の積み上げ棒グラフの
 * データ。カテゴリはインスタンスタイプと、1 始まりの連番を空白でつないだ文字列。
 */
export function reservationUtilizationChart(
  rows: readonly ReservationUtilizationDetailRow[],
): UtilizationChartData {
  return utilizationChartData(
    rows.map((row, index) => ({
      label: numberedLabel(row.instanceType, index + 1),
      utilizationPercentage: row.utilizationPercentage,
    })),
  );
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
