// Reservations ビューが使う Row 型。Raw の snake_case を camelCase へ写す。
// types/aws.ts は 1000 行を超えているため、この画面の型はここに置く。
export interface ReservationSummaryRow {
  startTime: string;
  endTime: string;
  service: string;
  coverage: ReservationCoverageRow[];
  utilization: ReservationUtilizationRow[];
  utilizationDetails: ReservationUtilizationDetailRow[];
  reservedInstances: ReservedInstanceRow[];
}

export interface ReservationCoverageRow {
  timePeriod: string;
  coverageHoursPercentage: number;
  onDemandHours: number;
  reservedHours: number;
  totalRunningHours: number;
  onDemandCost: number;
}

export interface ReservationUtilizationRow {
  timePeriod: string;
  utilizationPercentage: number;
  purchasedHours: number;
  totalActualHours: number;
  unusedHours: number;
  netRISavings: number;
}

export interface ReservationUtilizationDetailRow {
  subscriptionId: string;
  instanceType: string;
  count: number;
  scope: string;
  platform: string;
  startTime: string;
  endTime: string;
  utilizationPercentage: number;
  purchasedHours: number;
  totalActualHours: number;
  unusedHours: number;
}

export interface ReservedInstanceRow {
  id: string;
  instanceType: string;
  count: number;
  state: string;
  offeringType: string;
  scope: string;
  platform: string;
  multiAZ: boolean;
  startTime: string;
  endTime: string;
  durationSeconds: number;
  fixedPrice: number;
  usagePrice: number;
  currency: string;
}

export interface SavingsPlansSummaryRow {
  startTime: string;
  endTime: string;
  coverage: SavingsPlansCoverageRow[];
  utilization: SavingsPlansUtilizationRow;
  utilizationDetails: SavingsPlansUtilizationDetailRow[];
  savingsPlans: SavingsPlanRow[];
}

export interface SavingsPlansCoverageRow {
  service: string;
  timePeriod: string;
  coveragePercentage: number;
  spendCoveredBySavingsPlans: number;
  onDemandCost: number;
  totalCost: number;
}

export interface SavingsPlansUtilizationRow {
  utilizationPercentage: number;
  totalCommitment: number;
  usedCommitment: number;
  unusedCommitment: number;
  netSavings: number;
}

export interface SavingsPlansUtilizationDetailRow {
  arn: string;
  utilizationPercentage: number;
  totalCommitment: number;
  usedCommitment: number;
  unusedCommitment: number;
  netSavings: number;
}

export interface SavingsPlanRow {
  id: string;
  arn: string;
  type: string;
  state: string;
  commitment: number;
  currency: string;
  paymentOption: string;
  termSeconds: number;
  startTime: string;
  endTime: string;
  region: string;
  ec2InstanceFamily: string;
  upfrontPayment: number;
  recurringPayment: number;
  description: string;
}

export interface ReservationRecommendationSummaryRow {
  service: string;
  currencyCode: string;
  totalEstimatedMonthlySavingsAmount: string;
  totalEstimatedMonthlySavingsPercentage: string;
  recommendations: ReservationRecommendationRow[];
}

export interface ReservationRecommendationRow {
  service: string;
  accountScope: string;
  lookbackPeriodInDays: string;
  paymentOption: string;
  termInYears: string;
  instanceType: string;
  recommendedCount: string;
  estimatedMonthlyCost: string;
  estimatedMonthlyOnDemandCost: string;
  estimatedMonthlySavings: string;
  estimatedSavingsPercentage: string;
  currencyCode: string;
}

export interface SavingsPlansRecommendationSummaryRow {
  savingsPlansType: string;
  accountScope: string;
  lookbackPeriodInDays: string;
  paymentOption: string;
  termInYears: string;
  currencyCode: string;
  hourlyCommitmentToPurchase: string;
  estimatedMonthlySavingsAmount: string;
  estimatedSavingsPercentage: string;
  recommendations: SavingsPlansRecommendationRow[];
}

export interface SavingsPlansRecommendationRow {
  savingsPlansType: string;
  accountScope: string;
  lookbackPeriodInDays: string;
  paymentOption: string;
  termInYears: string;
  instanceFamily: string;
  hourlyCommitmentToPurchase: string;
  estimatedMonthlySavings: string;
  estimatedSavingsPercentage: string;
  estimatedROI: string;
  currencyCode: string;
}

export interface SavingsPlansRecommendationGenerationRow {
  recommendationId: string;
  generationStartedTime: string;
  estimatedCompletionTime: string;
}
