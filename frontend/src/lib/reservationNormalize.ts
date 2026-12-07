// Reservations ビューの Raw -> Row 変換。Raw は backend の snake_case JSON で、
// 画面は Row の camelCase だけを読む (types/aws.ts と types/reservation.ts の 2 層)。
import type {
  ReservationCoverageResourceRaw,
  ReservationRecommendationResourceRaw,
  ReservationRecommendationSummaryRaw,
  ReservationSummaryRaw,
  ReservationUtilizationDetailResourceRaw,
  ReservationUtilizationResourceRaw,
  ReservedInstanceResourceRaw,
  SavingsPlanResourceRaw,
  SavingsPlansCoverageResourceRaw,
  SavingsPlansRecommendationGenerationRaw,
  SavingsPlansRecommendationResourceRaw,
  SavingsPlansRecommendationSummaryRaw,
  SavingsPlansSummaryRaw,
  SavingsPlansUtilizationDetailResourceRaw,
  SavingsPlansUtilizationResourceRaw,
} from '../types/aws';
import type {
  ReservationCoverageRow,
  ReservationRecommendationRow,
  ReservationRecommendationSummaryRow,
  ReservationSummaryRow,
  ReservationUtilizationDetailRow,
  ReservationUtilizationRow,
  ReservedInstanceRow,
  SavingsPlanRow,
  SavingsPlansCoverageRow,
  SavingsPlansRecommendationGenerationRow,
  SavingsPlansRecommendationRow,
  SavingsPlansRecommendationSummaryRow,
  SavingsPlansSummaryRow,
  SavingsPlansUtilizationDetailRow,
  SavingsPlansUtilizationRow,
} from '../types/reservation';

function coverageRowFromRaw(raw: ReservationCoverageResourceRaw): ReservationCoverageRow {
  return {
    timePeriod: raw.time_period,
    coverageHoursPercentage: raw.coverage_hours_percentage,
    onDemandHours: raw.on_demand_hours,
    reservedHours: raw.reserved_hours,
    totalRunningHours: raw.total_running_hours,
    onDemandCost: raw.on_demand_cost,
  };
}

function utilizationRowFromRaw(raw: ReservationUtilizationResourceRaw): ReservationUtilizationRow {
  return {
    timePeriod: raw.time_period,
    utilizationPercentage: raw.utilization_percentage,
    purchasedHours: raw.purchased_hours,
    totalActualHours: raw.total_actual_hours,
    unusedHours: raw.unused_hours,
    netRISavings: raw.net_ri_savings,
  };
}

function utilizationDetailRowFromRaw(
  raw: ReservationUtilizationDetailResourceRaw,
): ReservationUtilizationDetailRow {
  return {
    subscriptionId: raw.subscription_id,
    instanceType: raw.instance_type,
    count: raw.count,
    scope: raw.scope,
    platform: raw.platform,
    startTime: raw.start_time,
    endTime: raw.end_time,
    utilizationPercentage: raw.utilization_percentage,
    purchasedHours: raw.purchased_hours,
    totalActualHours: raw.total_actual_hours,
    unusedHours: raw.unused_hours,
  };
}

function reservedInstanceRowFromRaw(raw: ReservedInstanceResourceRaw): ReservedInstanceRow {
  return {
    id: raw.id,
    instanceType: raw.instance_type,
    count: raw.count,
    state: raw.state,
    offeringType: raw.offering_type,
    scope: raw.scope,
    platform: raw.platform,
    multiAZ: raw.multi_az,
    startTime: raw.start_time,
    endTime: raw.end_time,
    durationSeconds: raw.duration_seconds,
    fixedPrice: raw.fixed_price,
    usagePrice: raw.usage_price,
    currency: raw.currency,
  };
}

/** 1 サービス分の RI サマリーを Row へ変換する。 */
export function reservationSummaryFromRaw(raw: ReservationSummaryRaw): ReservationSummaryRow {
  return {
    startTime: raw.start_time,
    endTime: raw.end_time,
    service: raw.service,
    coverage: raw.coverage.map(coverageRowFromRaw),
    utilization: raw.utilization.map(utilizationRowFromRaw),
    utilizationDetails: raw.utilization_details.map(utilizationDetailRowFromRaw),
    reservedInstances: raw.reserved_instances.map(reservedInstanceRowFromRaw),
  };
}

function savingsPlansCoverageRowFromRaw(
  raw: SavingsPlansCoverageResourceRaw,
): SavingsPlansCoverageRow {
  return {
    service: raw.service,
    timePeriod: raw.time_period,
    coveragePercentage: raw.coverage_percentage,
    spendCoveredBySavingsPlans: raw.spend_covered_by_savings_plans,
    onDemandCost: raw.on_demand_cost,
    totalCost: raw.total_cost,
  };
}

function savingsPlansUtilizationRowFromRaw(
  raw: SavingsPlansUtilizationResourceRaw,
): SavingsPlansUtilizationRow {
  return {
    utilizationPercentage: raw.utilization_percentage,
    totalCommitment: raw.total_commitment,
    usedCommitment: raw.used_commitment,
    unusedCommitment: raw.unused_commitment,
    netSavings: raw.net_savings,
  };
}

function savingsPlansUtilizationDetailRowFromRaw(
  raw: SavingsPlansUtilizationDetailResourceRaw,
): SavingsPlansUtilizationDetailRow {
  return {
    arn: raw.arn,
    utilizationPercentage: raw.utilization_percentage,
    totalCommitment: raw.total_commitment,
    usedCommitment: raw.used_commitment,
    unusedCommitment: raw.unused_commitment,
    netSavings: raw.net_savings,
  };
}

function savingsPlanRowFromRaw(raw: SavingsPlanResourceRaw): SavingsPlanRow {
  return {
    id: raw.id,
    arn: raw.arn,
    type: raw.type,
    state: raw.state,
    commitment: raw.commitment,
    currency: raw.currency,
    paymentOption: raw.payment_option,
    termSeconds: raw.term_seconds,
    startTime: raw.start_time,
    endTime: raw.end_time,
    region: raw.region,
    ec2InstanceFamily: raw.ec2_instance_family,
    upfrontPayment: raw.upfront_payment,
    recurringPayment: raw.recurring_payment,
    description: raw.description,
  };
}

/** Savings Plans のサマリーを Row へ変換する。 */
export function savingsPlansSummaryFromRaw(raw: SavingsPlansSummaryRaw): SavingsPlansSummaryRow {
  return {
    startTime: raw.start_time,
    endTime: raw.end_time,
    coverage: raw.coverage.map(savingsPlansCoverageRowFromRaw),
    utilization: savingsPlansUtilizationRowFromRaw(raw.utilization),
    utilizationDetails: raw.utilization_details.map(savingsPlansUtilizationDetailRowFromRaw),
    savingsPlans: raw.savings_plans.map(savingsPlanRowFromRaw),
  };
}

function reservationRecommendationRowFromRaw(
  raw: ReservationRecommendationResourceRaw,
): ReservationRecommendationRow {
  return {
    service: raw.service,
    accountScope: raw.account_scope,
    lookbackPeriodInDays: raw.lookback_period_in_days,
    paymentOption: raw.payment_option,
    termInYears: raw.term_in_years,
    instanceType: raw.instance_type,
    recommendedCount: raw.recommended_count,
    estimatedMonthlyCost: raw.estimated_monthly_cost,
    estimatedMonthlyOnDemandCost: raw.estimated_monthly_on_demand_cost,
    estimatedMonthlySavings: raw.estimated_monthly_savings,
    estimatedSavingsPercentage: raw.estimated_savings_percentage,
    currencyCode: raw.currency_code,
  };
}

/** RI の購入推奨を Row へ変換する。 */
export function reservationRecommendationSummaryFromRaw(
  raw: ReservationRecommendationSummaryRaw,
): ReservationRecommendationSummaryRow {
  return {
    service: raw.service,
    currencyCode: raw.currency_code,
    totalEstimatedMonthlySavingsAmount: raw.total_estimated_monthly_savings_amount,
    totalEstimatedMonthlySavingsPercentage: raw.total_estimated_monthly_savings_percentage,
    recommendations: raw.recommendations.map(reservationRecommendationRowFromRaw),
  };
}

function savingsPlansRecommendationRowFromRaw(
  raw: SavingsPlansRecommendationResourceRaw,
): SavingsPlansRecommendationRow {
  return {
    savingsPlansType: raw.savings_plans_type,
    accountScope: raw.account_scope,
    lookbackPeriodInDays: raw.lookback_period_in_days,
    paymentOption: raw.payment_option,
    termInYears: raw.term_in_years,
    instanceFamily: raw.instance_family,
    hourlyCommitmentToPurchase: raw.hourly_commitment_to_purchase,
    estimatedMonthlySavings: raw.estimated_monthly_savings,
    estimatedSavingsPercentage: raw.estimated_savings_percentage,
    estimatedROI: raw.estimated_roi,
    currencyCode: raw.currency_code,
  };
}

/** Savings Plans の購入推奨を Row へ変換する。 */
export function savingsPlansRecommendationSummaryFromRaw(
  raw: SavingsPlansRecommendationSummaryRaw,
): SavingsPlansRecommendationSummaryRow {
  return {
    savingsPlansType: raw.savings_plans_type,
    accountScope: raw.account_scope,
    lookbackPeriodInDays: raw.lookback_period_in_days,
    paymentOption: raw.payment_option,
    termInYears: raw.term_in_years,
    currencyCode: raw.currency_code,
    hourlyCommitmentToPurchase: raw.hourly_commitment_to_purchase,
    estimatedMonthlySavingsAmount: raw.estimated_monthly_savings_amount,
    estimatedSavingsPercentage: raw.estimated_savings_percentage,
    recommendations: raw.recommendations.map(savingsPlansRecommendationRowFromRaw),
  };
}

/** Savings Plans の購入推奨の生成開始応答を Row へ変換する。 */
export function savingsPlansRecommendationGenerationFromRaw(
  raw: SavingsPlansRecommendationGenerationRaw,
): SavingsPlansRecommendationGenerationRow {
  return {
    recommendationId: raw.recommendation_id,
    generationStartedTime: raw.generation_started_time,
    estimatedCompletionTime: raw.estimated_completion_time,
  };
}
