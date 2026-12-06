// 対応する要求: FR-33 (表示用の集計)
import { describe, expect, it } from 'vitest';
import {
  coverageSeries,
  latestCoveragePercentage,
  latestUtilizationPercentage,
  reservationExpiry,
  savingsPlanUtilizationByArn,
  utilizationSeries,
} from './reservationAggregate';
import type {
  ReservationCoverageRow,
  ReservationUtilizationRow,
  ReservedInstanceRow,
  SavingsPlansUtilizationDetailRow,
} from '../types/reservation';

function coverage(timePeriod: string, percentage: number): ReservationCoverageRow {
  return {
    timePeriod,
    coverageHoursPercentage: percentage,
    onDemandHours: 0,
    reservedHours: 0,
    totalRunningHours: 0,
    onDemandCost: 0,
  };
}

function utilization(timePeriod: string, percentage: number): ReservationUtilizationRow {
  return {
    timePeriod,
    utilizationPercentage: percentage,
    purchasedHours: 0,
    totalActualHours: 0,
    unusedHours: 0,
    netRISavings: 0,
  };
}

function reservedInstance(overrides: Partial<ReservedInstanceRow> = {}): ReservedInstanceRow {
  return {
    id: 'ri-1',
    instanceType: 'm5.large',
    count: 1,
    state: 'active',
    offeringType: 'All Upfront',
    scope: 'Region',
    platform: 'Linux/UNIX',
    multiAZ: false,
    startTime: '2026-01-01T00:00:00Z',
    endTime: '2027-01-01T00:00:00Z',
    durationSeconds: 31536000,
    fixedPrice: 0,
    usagePrice: 0,
    currency: 'USD',
    ...overrides,
  };
}

function savingsPlansUtilizationDetail(
  overrides: Partial<SavingsPlansUtilizationDetailRow> = {},
): SavingsPlansUtilizationDetailRow {
  return {
    arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-1',
    utilizationPercentage: 90,
    totalCommitment: 100,
    usedCommitment: 90,
    unusedCommitment: 10,
    netSavings: 20,
    ...overrides,
  };
}

describe('savingsPlanUtilizationByArn', () => {
  it('ARN ごとに使用率の行を引ける Map にする', () => {
    const first = savingsPlansUtilizationDetail({
      arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-1',
      utilizationPercentage: 95,
    });
    const second = savingsPlansUtilizationDetail({
      arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-2',
      utilizationPercentage: 80,
    });

    const byArn = savingsPlanUtilizationByArn([first, second]);

    expect(byArn.size).toBe(2);
    expect(byArn.get(first.arn)).toEqual(first);
    expect(byArn.get(second.arn)).toEqual(second);
  });

  it('一致しない ARN は Map に無い', () => {
    const byArn = savingsPlanUtilizationByArn([
      savingsPlansUtilizationDetail({ arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-1' }),
    ]);

    expect(byArn.has('arn:aws:savingsplans::123456789012:savingsplan/sp-2')).toBe(false);
  });
});

describe('latestCoveragePercentage', () => {
  it('timePeriod が最も新しい行の値を返す (入力順に依存しない)', () => {
    const rows = [
      coverage('2026-11-03', 90),
      coverage('2026-11-01', 10),
      coverage('2026-11-02', 50),
    ];
    expect(latestCoveragePercentage(rows)).toBe(90);
  });

  it('行が空のときは 0 を返す', () => {
    expect(latestCoveragePercentage([])).toBe(0);
  });
});

describe('latestUtilizationPercentage', () => {
  it('timePeriod が最も新しい行の値を返す', () => {
    const rows = [
      utilization('2026-11-02', 75),
      utilization('2026-11-04', 95),
      utilization('2026-11-03', 85),
    ];
    expect(latestUtilizationPercentage(rows)).toBe(95);
  });

  it('行が空のときは 0 を返す', () => {
    expect(latestUtilizationPercentage([])).toBe(0);
  });
});

describe('coverageSeries / utilizationSeries', () => {
  it('系列名と点の数を固定する', () => {
    const coverageSeriesValue = coverageSeries([
      coverage('2026-11-01', 10),
      coverage('2026-11-02', 20),
    ]);
    expect(coverageSeriesValue.name).toBe('Coverage');
    expect(coverageSeriesValue.points).toEqual([
      { t: Date.parse('2026-11-01'), v: 10 },
      { t: Date.parse('2026-11-02'), v: 20 },
    ]);

    const utilizationSeriesValue = utilizationSeries([
      utilization('2026-11-01', 30),
      utilization('2026-11-02', 40),
      utilization('2026-11-03', 50),
    ]);
    expect(utilizationSeriesValue.name).toBe('Utilization');
    expect(utilizationSeriesValue.points).toHaveLength(3);
    expect(utilizationSeriesValue.points[2]).toEqual({ t: Date.parse('2026-11-03'), v: 50 });
  });

  it('行が空のときは空の points を返す', () => {
    expect(coverageSeries([]).points).toEqual([]);
    expect(utilizationSeries([]).points).toEqual([]);
  });
});

describe('reservationExpiry', () => {
  it('終了日があるときは API が返す終了日を返す (EC2)', () => {
    expect(reservationExpiry(reservedInstance({ endTime: '2027-01-01T00:00:00Z' }))).toBe(
      '2027-01-01T00:00:00Z',
    );
  });

  it('終了日が空のときは開始日と予約期間から算出する (RDS、ElastiCache、OpenSearch)', () => {
    // 2026-01-01T00:00:00Z + 365 日 = 2027-01-01T00:00:00Z
    expect(
      reservationExpiry(
        reservedInstance({
          endTime: '',
          startTime: '2026-01-01T00:00:00Z',
          durationSeconds: 31536000,
        }),
      ),
    ).toBe('2027-01-01T00:00:00.000Z');
  });

  it('開始日が解釈できず予約期間も無いときは空文字を返す', () => {
    expect(
      reservationExpiry(
        reservedInstance({ endTime: '', startTime: 'not-a-date', durationSeconds: 0 }),
      ),
    ).toBe('');
  });
});
