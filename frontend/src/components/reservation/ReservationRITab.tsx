// Reservations ビューの RI 部分。選んだサービスのサマリー、カバレッジと使用率の推移、
// 購入済み RI ごとの使用率、購入済み RI の一覧、購入推奨を表示する。
import type { UseQueryResult } from '@tanstack/react-query';
import type { ReservationRecommendationQueryOptions } from '../../api/endpoints';
import { ErrorBanner } from '../ErrorBanner';
import { Stat } from '../primitives';
import { TimeseriesChart } from '../charts/TimeseriesChart';
import { ReservationUtilizationChart } from '../charts/ReservationUtilizationChart';
import {
  coverageSeries,
  latestCoveragePercentage,
  latestUtilizationPercentage,
  reservationUtilizationChart,
  utilizationSeries,
} from '../../lib/reservationAggregate';
import {
  formatReservationAmount,
  formatReservationDateTime,
  formatReservationExpiry,
  formatReservationPercent,
} from '../../lib/reservationFormat';
import {
  RESERVATION_LOOKBACK_OPTIONS,
  RESERVATION_PAYMENT_OPTIONS,
  RESERVATION_TERM_OPTIONS,
} from '../../lib/reservationOptions';
import { isSSOExpiredError } from '../../lib/ssoError';
import type {
  ReservationRecommendationRow,
  ReservationRecommendationSummaryRow,
  ReservationSummaryRow,
  ReservationUtilizationDetailRow,
  ReservedInstanceRow,
} from '../../types/reservation';
import { ReservationSelect } from './ReservationSelect';
import { ReservationTable } from './ReservationTable';

export interface ReservationRITabProps {
  reservations: UseQueryResult<ReservationSummaryRow>;
  recommendation: UseQueryResult<ReservationRecommendationSummaryRow>;
  options: ReservationRecommendationQueryOptions;
  onOptionsChange: (next: ReservationRecommendationQueryOptions) => void;
}

const RESERVED_INSTANCE_HEADERS = ['Type', 'Count', 'State', 'Start', 'Expiry', 'Payment'];

const UTILIZATION_DETAIL_HEADERS = [
  '#',
  'Subscription ID',
  'Type',
  'Count',
  'Scope',
  'Platform',
  'Start',
  'Expiry',
  'Utilization',
  'Purchased',
  'Actual',
  'Unused',
];

const RECOMMENDATION_HEADERS = [
  'Instance type',
  'Recommended',
  'Est. monthly cost',
  'Est. monthly savings',
];

function reservedInstanceRows(rows: ReservedInstanceRow[]): string[][] {
  return rows.map((row) => [
    row.instanceType,
    String(row.count),
    row.state,
    formatReservationDateTime(row.startTime),
    formatReservationExpiry(row),
    row.offeringType,
  ]);
}

function utilizationDetailRows(rows: ReservationUtilizationDetailRow[]): string[][] {
  return rows.map((row, index) => [
    `#${index + 1}`,
    row.subscriptionId,
    row.instanceType,
    String(row.count),
    row.scope,
    row.platform,
    formatReservationDateTime(row.startTime),
    formatReservationDateTime(row.endTime),
    formatReservationPercent(row.utilizationPercentage),
    formatReservationAmount(row.purchasedHours),
    formatReservationAmount(row.totalActualHours),
    formatReservationAmount(row.unusedHours),
  ]);
}

function recommendationRows(rows: ReservationRecommendationRow[]): string[][] {
  return rows.map((row) => [
    row.instanceType,
    row.recommendedCount,
    formatReservationAmount(row.estimatedMonthlyCost),
    formatReservationAmount(row.estimatedMonthlySavings),
  ]);
}

interface ReservationRIStatsProps {
  reservedCount: number;
  coveragePercentage: number;
  utilizationPercentage: number;
}

function ReservationRIStats({
  reservedCount,
  coveragePercentage,
  utilizationPercentage,
}: ReservationRIStatsProps) {
  return (
    <div className="stats reservation-summary">
      {/* Purchased RIs は購入レコード数 (呼び出し元の reservedInstances.length)。同じレコードの
          count は数量として一覧に別に表示する。 */}
      <Stat label="Purchased RIs" value={reservedCount} />
      <Stat label="Coverage" value={formatReservationPercent(coveragePercentage)} />
      <Stat label="Utilization" value={formatReservationPercent(utilizationPercentage)} />
    </div>
  );
}

interface ReservationRIRecommendationPanelProps {
  options: ReservationRecommendationQueryOptions;
  onOptionsChange: (next: ReservationRecommendationQueryOptions) => void;
  totalSavings: string | undefined;
  error: unknown;
}

function ReservationRIRecommendationPanel({
  options,
  onOptionsChange,
  totalSavings,
  error,
}: ReservationRIRecommendationPanelProps) {
  return (
    <div className="reservation-section">
      <div className="reservation-section-title">RI recommendation options</div>
      <div className="reservation-controls">
        <ReservationSelect
          title="Recommendation lookback"
          value={options.lookback}
          options={RESERVATION_LOOKBACK_OPTIONS}
          onChange={(value) => onOptionsChange({ ...options, lookback: value })}
        />
        <ReservationSelect
          title="Recommendation term"
          value={options.term}
          options={RESERVATION_TERM_OPTIONS}
          onChange={(value) => onOptionsChange({ ...options, term: value })}
        />
        <ReservationSelect
          title="Recommendation payment option"
          value={options.payment}
          options={RESERVATION_PAYMENT_OPTIONS}
          onChange={(value) => onOptionsChange({ ...options, payment: value })}
        />
      </div>
      {totalSavings !== undefined && (
        <div className="reservation-note">
          Total estimated monthly savings: {formatReservationAmount(totalSavings)}
        </div>
      )}
      {!isSSOExpiredError(error) && error !== null && <ErrorBanner error={error} />}
    </div>
  );
}

export function ReservationRITab({
  reservations,
  recommendation,
  options,
  onOptionsChange,
}: ReservationRITabProps) {
  const coverage = reservations.data?.coverage ?? [];
  const utilization = reservations.data?.utilization ?? [];
  const utilizationDetails = reservations.data?.utilizationDetails ?? [];
  const reservedInstances = reservations.data?.reservedInstances ?? [];
  const chartSeries = [coverageSeries(coverage), utilizationSeries(utilization)].filter(
    (series) => series.points.length > 0,
  );
  const utilizationChart = reservationUtilizationChart(utilizationDetails);

  return (
    <>
      {!isSSOExpiredError(reservations.error) && reservations.error !== null && (
        <ErrorBanner error={reservations.error} />
      )}

      <ReservationRIStats
        reservedCount={reservedInstances.length}
        coveragePercentage={latestCoveragePercentage(coverage)}
        utilizationPercentage={latestUtilizationPercentage(utilization)}
      />

      <div className="reservation-section">
        <div className="reservation-section-title">Coverage &amp; utilization</div>
        <TimeseriesChart
          series={chartSeries}
          height={240}
          valueFormatter={formatReservationPercent}
        />
      </div>

      <ReservationTable
        title="Purchased reserved instances"
        headers={RESERVED_INSTANCE_HEADERS}
        rows={reservedInstanceRows(reservedInstances)}
        emptyText="No reserved instances"
      />

      <div className="reservation-section">
        <div className="reservation-section-title">Utilization by Reserved Instance</div>
        <ReservationUtilizationChart
          categories={utilizationChart.categories}
          used={utilizationChart.used}
          unused={utilizationChart.unused}
          height={240}
        />
      </div>

      <ReservationTable
        title="RI utilization by subscription"
        headers={UTILIZATION_DETAIL_HEADERS}
        rows={utilizationDetailRows(utilizationDetails)}
        emptyText="No utilization details"
      />

      <ReservationRIRecommendationPanel
        options={options}
        onOptionsChange={onOptionsChange}
        totalSavings={recommendation.data?.totalEstimatedMonthlySavingsAmount}
        error={recommendation.error}
      />

      <ReservationTable
        title="RI purchase recommendations"
        headers={RECOMMENDATION_HEADERS}
        rows={recommendationRows(recommendation.data?.recommendations ?? [])}
        emptyText="No recommendations"
      />
    </>
  );
}
