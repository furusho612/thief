// Reservations ビューの Savings Plans タブ。サービスを横断するため、RI のサービス切替とは
// 別のタブに購入済みの件数、全体の使用率、サービス別のカバレッジ、購入推奨を表示する。
import type { UseMutationResult, UseQueryResult } from '@tanstack/react-query';
import type { SavingsPlansRecommendationQueryOptions } from '../../api/endpoints';
import type {
  SavingsPlansRecommendationGenerationInput,
  SavingsPlansRecommendationsInput,
} from '../../api/reservationQueries';
import { ErrorBanner } from '../ErrorBanner';
import { Button, Stat } from '../primitives';
import { ReservationUtilizationChart } from '../charts/ReservationUtilizationChart';
import {
  planTypeLabel,
  savingsPlansUtilizationChart,
  savingsPlanUtilizationByArn,
} from '../../lib/reservationAggregate';
import {
  formatReservationAmount,
  formatReservationDateTime,
  formatReservationPercent,
} from '../../lib/reservationFormat';
import {
  RESERVATION_LOOKBACK_OPTIONS,
  RESERVATION_PAYMENT_OPTIONS,
  RESERVATION_TERM_OPTIONS,
  SAVINGS_PLANS_TYPE_OPTIONS,
} from '../../lib/reservationOptions';
import { isSSOExpiredError } from '../../lib/ssoError';
import type {
  SavingsPlanRow,
  SavingsPlansCoverageRow,
  SavingsPlansRecommendationGenerationRow,
  SavingsPlansRecommendationRow,
  SavingsPlansRecommendationSummaryRow,
  SavingsPlansSummaryRow,
  SavingsPlansUtilizationDetailRow,
  SavingsPlansUtilizationRow,
} from '../../types/reservation';
import { ReservationSelect } from './ReservationSelect';
import { ReservationTable } from './ReservationTable';

export interface SavingsPlansRecommendationState {
  recommendations: UseMutationResult<
    SavingsPlansRecommendationSummaryRow,
    Error,
    SavingsPlansRecommendationsInput
  >;
  generation: UseMutationResult<
    SavingsPlansRecommendationGenerationRow,
    Error,
    SavingsPlansRecommendationGenerationInput
  >;
}

export interface ReservationSavingsPlansSectionProps {
  profile: string;
  summary: UseQueryResult<SavingsPlansSummaryRow>;
  recommendation: SavingsPlansRecommendationState;
  options: SavingsPlansRecommendationQueryOptions;
  onOptionsChange: (next: SavingsPlansRecommendationQueryOptions) => void;
}

const COVERAGE_HEADERS = ['Service', 'Coverage', 'On-demand cost', 'Total cost'];
const PLAN_HEADERS = ['Type', 'Commitment', 'State', 'Payment', 'Start', 'Expiry', 'Utilization'];
const RECOMMENDATION_HEADERS = ['Instance family', 'Hourly commitment', 'Est. monthly savings'];

function coverageRows(rows: SavingsPlansCoverageRow[]): string[][] {
  return rows.map((row) => [
    row.service,
    formatReservationPercent(row.coveragePercentage),
    formatReservationAmount(row.onDemandCost),
    formatReservationAmount(row.totalCost),
  ]);
}

function planRows(
  rows: SavingsPlanRow[],
  utilizationByArn: ReadonlyMap<string, SavingsPlansUtilizationDetailRow>,
): string[][] {
  return rows.map((row, index) => {
    const utilization = utilizationByArn.get(row.arn);
    return [
      planTypeLabel(row, index + 1),
      formatReservationAmount(row.commitment),
      row.state,
      row.paymentOption,
      formatReservationDateTime(row.startTime),
      formatReservationDateTime(row.endTime),
      utilization === undefined ? '-' : formatReservationPercent(utilization.utilizationPercentage),
    ];
  });
}

function recommendationRows(rows: SavingsPlansRecommendationRow[]): string[][] {
  return rows.map((row) => [
    row.instanceFamily,
    formatReservationAmount(row.hourlyCommitmentToPurchase),
    formatReservationAmount(row.estimatedMonthlySavings),
  ]);
}

interface SavingsPlansStatsProps {
  planCount: number;
  utilization: SavingsPlansUtilizationRow | undefined;
}

function SavingsPlansStats({ planCount, utilization }: SavingsPlansStatsProps) {
  return (
    <div className="stats reservation-summary">
      <Stat label="Purchased Savings Plans" value={planCount} />
      <Stat
        label="Overall utilization"
        value={
          utilization === undefined
            ? '-'
            : formatReservationPercent(utilization.utilizationPercentage)
        }
      />
      <Stat
        label="Total commitment"
        value={
          utilization === undefined ? '-' : formatReservationAmount(utilization.totalCommitment)
        }
      />
      <Stat
        label="Net savings"
        value={utilization === undefined ? '-' : formatReservationAmount(utilization.netSavings)}
      />
    </div>
  );
}

interface SavingsPlansRecommendationPanelProps {
  profile: string;
  options: SavingsPlansRecommendationQueryOptions;
  onOptionsChange: (next: SavingsPlansRecommendationQueryOptions) => void;
  state: SavingsPlansRecommendationState;
}

function SavingsPlansRecommendationPanel({
  profile,
  options,
  onOptionsChange,
  state,
}: SavingsPlansRecommendationPanelProps) {
  const { recommendations, generation } = state;
  return (
    <div className="reservation-section">
      <div className="reservation-section-title">Savings Plans recommendation options</div>
      <div className="reservation-controls">
        <ReservationSelect
          title="Savings Plans type"
          value={options.type}
          options={SAVINGS_PLANS_TYPE_OPTIONS}
          onChange={(value) => onOptionsChange({ ...options, type: value })}
        />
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
        <Button
          size="sm"
          onClick={() => generation.mutate({ profile, options })}
          disabled={generation.isPending}
        >
          Generate recommendations
        </Button>
        <Button
          size="sm"
          variant="ghost"
          onClick={() => recommendations.mutate({ profile, options })}
          disabled={recommendations.isPending}
        >
          Reload
        </Button>
      </div>

      {generation.isPending && <div className="reservation-note">Starting generation…</div>}
      {generation.data !== undefined && (
        <div className="reservation-note">
          {`Estimated completion: ${formatReservationDateTime(
            generation.data.estimatedCompletionTime,
          )}`}
        </div>
      )}
      {!isSSOExpiredError(generation.error) && generation.error !== null && (
        <ErrorBanner error={generation.error} />
      )}
      {recommendations.isPending && (
        <div className="reservation-note">Loading recommendations…</div>
      )}
      {recommendations.data !== undefined && (
        <div className="reservation-note">
          {`Hourly commitment: ${formatReservationAmount(
            recommendations.data.hourlyCommitmentToPurchase,
          )} / Estimated monthly savings: ${formatReservationAmount(
            recommendations.data.estimatedMonthlySavingsAmount,
          )}`}
        </div>
      )}
      {!isSSOExpiredError(recommendations.error) && recommendations.error !== null && (
        <ErrorBanner error={recommendations.error} />
      )}
    </div>
  );
}

export function ReservationSavingsPlansSection({
  profile,
  summary,
  recommendation,
  options,
  onOptionsChange,
}: ReservationSavingsPlansSectionProps) {
  const coverage = summary.data?.coverage ?? [];
  const plans = summary.data?.savingsPlans ?? [];
  const utilizationDetails = summary.data?.utilizationDetails ?? [];
  const utilizationByArn = savingsPlanUtilizationByArn(utilizationDetails);
  const chart = savingsPlansUtilizationChart(plans, utilizationByArn);

  return (
    <div className="reservation-sp">
      <div className="reservation-section-title">Savings Plans</div>

      {!isSSOExpiredError(summary.error) && summary.error !== null && (
        <ErrorBanner error={summary.error} />
      )}

      <SavingsPlansStats planCount={plans.length} utilization={summary.data?.utilization} />

      <ReservationTable
        title="Coverage by service"
        headers={COVERAGE_HEADERS}
        rows={coverageRows(coverage)}
        emptyText="No coverage"
      />

      <div className="reservation-section">
        <div className="reservation-section-title">Utilization by Savings Plan</div>
        <ReservationUtilizationChart
          categories={chart.categories}
          used={chart.used}
          unused={chart.unused}
          height={240}
        />
      </div>

      <ReservationTable
        title="Purchased Savings Plans"
        headers={PLAN_HEADERS}
        rows={planRows(plans, utilizationByArn)}
        emptyText="No Savings Plans"
      />

      <SavingsPlansRecommendationPanel
        profile={profile}
        options={options}
        onOptionsChange={onOptionsChange}
        state={recommendation}
      />

      <ReservationTable
        title="Savings Plans purchase recommendations"
        headers={RECOMMENDATION_HEADERS}
        rows={recommendationRows(recommendation.recommendations.data?.recommendations ?? [])}
        emptyText="No recommendations"
      />
    </div>
  );
}
