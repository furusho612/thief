import { describe, expect, it } from 'vitest';
import {
  reservationRecommendationSummaryFromRaw,
  reservationSummaryFromRaw,
  savingsPlansRecommendationGenerationFromRaw,
  savingsPlansRecommendationSummaryFromRaw,
  savingsPlansSummaryFromRaw,
} from './reservationNormalize';
import type {
  ReservationRecommendationSummaryRaw,
  ReservationSummaryRaw,
  SavingsPlansRecommendationGenerationRaw,
  SavingsPlansRecommendationSummaryRaw,
  SavingsPlansSummaryRaw,
} from '../types/aws';

const RESERVATION_RAW: ReservationSummaryRaw = {
  start_time: '2026-11-01',
  end_time: '2026-12-01',
  service: 'ec2',
  coverage: [
    {
      time_period: '2026-11-01',
      coverage_hours_percentage: 62.5,
      on_demand_hours: 3,
      reserved_hours: 5,
      total_running_hours: 8,
      on_demand_cost: 12.5,
    },
  ],
  utilization: [
    {
      time_period: '2026-11-01',
      utilization_percentage: 81.25,
      purchased_hours: 6.5,
      total_actual_hours: 8,
      unused_hours: 1.5,
      net_ri_savings: 30.25,
    },
  ],
  utilization_details: [
    {
      subscription_id: 'sub-1',
      instance_type: 'm5.large',
      count: 2,
      scope: 'Region',
      platform: 'Linux/UNIX',
      start_time: '2026-01-01T00:00:00Z',
      end_time: '2027-01-01T00:00:00Z',
      utilization_percentage: 75,
      purchased_hours: 30,
      total_actual_hours: 22.5,
      unused_hours: 7.5,
    },
  ],
  reserved_instances: [
    {
      id: 'ri-1',
      instance_type: 'm5.large',
      count: 2,
      state: 'active',
      offering_type: 'All Upfront',
      scope: 'Region',
      platform: 'Linux/UNIX',
      multi_az: false,
      start_time: '2026-01-01T00:00:00Z',
      end_time: '2027-01-01T00:00:00Z',
      duration_seconds: 31536000,
      fixed_price: 1200,
      usage_price: 0.01,
      currency: 'USD',
    },
  ],
};

const SAVINGS_PLANS_RAW: SavingsPlansSummaryRaw = {
  start_time: '2026-11-01',
  end_time: '2026-12-01',
  coverage: [
    {
      service: 'Amazon EC2',
      time_period: '2026-11-01',
      coverage_percentage: 55.5,
      spend_covered_by_savings_plans: 100,
      on_demand_cost: 20,
      total_cost: 120,
    },
  ],
  utilization: {
    utilization_percentage: 88.5,
    total_commitment: 200,
    used_commitment: 177,
    unused_commitment: 23,
    net_savings: 45.75,
  },
  utilization_details: [
    {
      arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-1',
      utilization_percentage: 80,
      total_commitment: 100,
      used_commitment: 80,
      unused_commitment: 20,
      net_savings: 5.5,
    },
  ],
  savings_plans: [
    {
      id: 'sp-1',
      arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-1',
      type: 'Compute',
      state: 'active',
      commitment: 0.42,
      currency: 'USD',
      payment_option: 'No Upfront',
      term_seconds: 31536000,
      start_time: '2026-01-01T00:00:00Z',
      end_time: '2027-01-01T00:00:00Z',
      region: 'us-east-1',
      ec2_instance_family: 'm5',
      upfront_payment: 0,
      recurring_payment: 0.42,
      description: 'Compute Savings Plan',
    },
  ],
};

const RESERVATION_RECOMMENDATION_RAW: ReservationRecommendationSummaryRaw = {
  service: 'ec2',
  currency_code: 'USD',
  total_estimated_monthly_savings_amount: '24.5',
  total_estimated_monthly_savings_percentage: '15.2',
  recommendations: [
    {
      service: 'ec2',
      account_scope: 'Payer',
      lookback_period_in_days: '30',
      payment_option: 'No Upfront',
      term_in_years: '1',
      instance_type: 'c5.large',
      recommended_count: '2',
      estimated_monthly_cost: '100',
      estimated_monthly_on_demand_cost: '130',
      estimated_monthly_savings: '30',
      estimated_savings_percentage: '23.1',
      currency_code: 'USD',
    },
  ],
};

const SAVINGS_PLANS_RECOMMENDATION_RAW: SavingsPlansRecommendationSummaryRaw = {
  savings_plans_type: 'COMPUTE_SP',
  account_scope: 'Payer',
  lookback_period_in_days: '30',
  payment_option: 'No Upfront',
  term_in_years: '1',
  currency_code: 'USD',
  hourly_commitment_to_purchase: '0.42',
  estimated_monthly_savings_amount: '12.5',
  estimated_savings_percentage: '10.4',
  recommendations: [
    {
      savings_plans_type: 'COMPUTE_SP',
      account_scope: 'Payer',
      lookback_period_in_days: '30',
      payment_option: 'No Upfront',
      term_in_years: '1',
      instance_family: 'm5',
      hourly_commitment_to_purchase: '0.42',
      estimated_monthly_savings: '12.5',
      estimated_savings_percentage: '10.4',
      estimated_roi: '0.33',
      currency_code: 'USD',
    },
  ],
};

const GENERATION_RAW: SavingsPlansRecommendationGenerationRaw = {
  recommendation_id: 'rec-1',
  generation_started_time: '2026-12-06T00:00:00Z',
  estimated_completion_time: '2026-12-06T01:00:00Z',
};

describe('reservationSummaryFromRaw', () => {
  it('カバレッジ、使用率、購入済み RI の全フィールドを写す', () => {
    const row = reservationSummaryFromRaw(RESERVATION_RAW);
    expect(row).toEqual({
      startTime: '2026-11-01',
      endTime: '2026-12-01',
      service: 'ec2',
      coverage: [
        {
          timePeriod: '2026-11-01',
          coverageHoursPercentage: 62.5,
          onDemandHours: 3,
          reservedHours: 5,
          totalRunningHours: 8,
          onDemandCost: 12.5,
        },
      ],
      utilization: [
        {
          timePeriod: '2026-11-01',
          utilizationPercentage: 81.25,
          purchasedHours: 6.5,
          totalActualHours: 8,
          unusedHours: 1.5,
          netRISavings: 30.25,
        },
      ],
      utilizationDetails: [
        {
          subscriptionId: 'sub-1',
          instanceType: 'm5.large',
          count: 2,
          scope: 'Region',
          platform: 'Linux/UNIX',
          startTime: '2026-01-01T00:00:00Z',
          endTime: '2027-01-01T00:00:00Z',
          utilizationPercentage: 75,
          purchasedHours: 30,
          totalActualHours: 22.5,
          unusedHours: 7.5,
        },
      ],
      reservedInstances: [
        {
          id: 'ri-1',
          instanceType: 'm5.large',
          count: 2,
          state: 'active',
          offeringType: 'All Upfront',
          scope: 'Region',
          platform: 'Linux/UNIX',
          multiAZ: false,
          startTime: '2026-01-01T00:00:00Z',
          endTime: '2027-01-01T00:00:00Z',
          durationSeconds: 31536000,
          fixedPrice: 1200,
          usagePrice: 0.01,
          currency: 'USD',
        },
      ],
    });
  });

  it('空の配列を空のまま保つ', () => {
    const row = reservationSummaryFromRaw({
      start_time: '',
      end_time: '',
      service: 'rds',
      coverage: [],
      utilization: [],
      utilization_details: [],
      reserved_instances: [],
    });
    expect(row.coverage).toEqual([]);
    expect(row.utilization).toEqual([]);
    expect(row.utilizationDetails).toEqual([]);
    expect(row.reservedInstances).toEqual([]);
  });
});

describe('savingsPlansSummaryFromRaw', () => {
  it('全体の使用率、サービス別カバレッジ、購入済み一覧を写す', () => {
    const row = savingsPlansSummaryFromRaw(SAVINGS_PLANS_RAW);
    expect(row.utilization).toEqual({
      utilizationPercentage: 88.5,
      totalCommitment: 200,
      usedCommitment: 177,
      unusedCommitment: 23,
      netSavings: 45.75,
    });
    expect(row.coverage).toEqual([
      {
        service: 'Amazon EC2',
        timePeriod: '2026-11-01',
        coveragePercentage: 55.5,
        spendCoveredBySavingsPlans: 100,
        onDemandCost: 20,
        totalCost: 120,
      },
    ]);
    expect(row.utilizationDetails).toEqual([
      {
        arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-1',
        utilizationPercentage: 80,
        totalCommitment: 100,
        usedCommitment: 80,
        unusedCommitment: 20,
        netSavings: 5.5,
      },
    ]);
    expect(row.savingsPlans).toEqual([
      {
        id: 'sp-1',
        arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-1',
        type: 'Compute',
        state: 'active',
        commitment: 0.42,
        currency: 'USD',
        paymentOption: 'No Upfront',
        termSeconds: 31536000,
        startTime: '2026-01-01T00:00:00Z',
        endTime: '2027-01-01T00:00:00Z',
        region: 'us-east-1',
        ec2InstanceFamily: 'm5',
        upfrontPayment: 0,
        recurringPayment: 0.42,
        description: 'Compute Savings Plan',
      },
    ]);
  });
});

describe('reservationRecommendationSummaryFromRaw', () => {
  it('合計と購入推奨の全フィールドを写す', () => {
    const row = reservationRecommendationSummaryFromRaw(RESERVATION_RECOMMENDATION_RAW);
    expect(row.totalEstimatedMonthlySavingsAmount).toBe('24.5');
    expect(row.totalEstimatedMonthlySavingsPercentage).toBe('15.2');
    expect(row.recommendations).toEqual([
      {
        service: 'ec2',
        accountScope: 'Payer',
        lookbackPeriodInDays: '30',
        paymentOption: 'No Upfront',
        termInYears: '1',
        instanceType: 'c5.large',
        recommendedCount: '2',
        estimatedMonthlyCost: '100',
        estimatedMonthlyOnDemandCost: '130',
        estimatedMonthlySavings: '30',
        estimatedSavingsPercentage: '23.1',
        currencyCode: 'USD',
      },
    ]);
  });
});

describe('savingsPlansRecommendationSummaryFromRaw', () => {
  it('全体のコミットメントと購入推奨の全フィールドを写す', () => {
    const row = savingsPlansRecommendationSummaryFromRaw(SAVINGS_PLANS_RECOMMENDATION_RAW);
    expect(row.hourlyCommitmentToPurchase).toBe('0.42');
    expect(row.estimatedMonthlySavingsAmount).toBe('12.5');
    expect(row.recommendations).toEqual([
      {
        savingsPlansType: 'COMPUTE_SP',
        accountScope: 'Payer',
        lookbackPeriodInDays: '30',
        paymentOption: 'No Upfront',
        termInYears: '1',
        instanceFamily: 'm5',
        hourlyCommitmentToPurchase: '0.42',
        estimatedMonthlySavings: '12.5',
        estimatedSavingsPercentage: '10.4',
        estimatedROI: '0.33',
        currencyCode: 'USD',
      },
    ]);
  });
});

describe('savingsPlansRecommendationGenerationFromRaw', () => {
  it('生成の ID と時刻を写す', () => {
    expect(savingsPlansRecommendationGenerationFromRaw(GENERATION_RAW)).toEqual({
      recommendationId: 'rec-1',
      generationStartedTime: '2026-12-06T00:00:00Z',
      estimatedCompletionTime: '2026-12-06T01:00:00Z',
    });
  });
});
