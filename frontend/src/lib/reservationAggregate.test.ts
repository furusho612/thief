// 対応する要求: FR-33 (表示用の集計)
import { describe, expect, it } from 'vitest';
import {
  coverageSeries,
  latestCoveragePercentage,
  latestUtilizationPercentage,
  reservationExpiry,
  reservationUtilizationChart,
  savingsPlansUtilizationChart,
  savingsPlanUtilizationByArn,
  utilizationSeries,
} from './reservationAggregate';
import type {
  ReservationCoverageRow,
  ReservationUtilizationDetailRow,
  ReservationUtilizationRow,
  ReservedInstanceRow,
  SavingsPlanRow,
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

function reservationUtilizationDetail(
  overrides: Partial<ReservationUtilizationDetailRow> = {},
): ReservationUtilizationDetailRow {
  return {
    subscriptionId: 's16',
    instanceType: 'm5.large',
    count: 2,
    scope: 'Region',
    platform: 'Linux/UNIX',
    startTime: '2026-01-01T00:00:00Z',
    endTime: '2027-01-01T00:00:00Z',
    utilizationPercentage: 90,
    purchasedHours: 100,
    totalActualHours: 90,
    unusedHours: 10,
    ...overrides,
  };
}

function savingsPlan(overrides: Partial<SavingsPlanRow> = {}): SavingsPlanRow {
  return {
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
    ...overrides,
  };
}

describe('savingsPlansUtilizationChart', () => {
  it('購入済みの順に、種類とインスタンスファミリと連番をラベルにし、Used と Unused を積み上げる', () => {
    const first = savingsPlan();
    const second = savingsPlan({
      id: 'sp-2',
      arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-2',
      type: 'EC2Instance',
      ec2InstanceFamily: 'c5',
    });

    const chart = savingsPlansUtilizationChart(
      [first, second],
      savingsPlanUtilizationByArn([
        savingsPlansUtilizationDetail({ arn: first.arn, utilizationPercentage: 90 }),
        savingsPlansUtilizationDetail({ arn: second.arn, utilizationPercentage: 80 }),
      ]),
    );

    expect(chart).toEqual({
      categories: ['Compute m5 #1', 'EC2Instance c5 #2'],
      used: [90, 80],
      unused: [10, 20],
    });
  });

  it('同じ種類とインスタンスファミリのプランにも連番を付ける', () => {
    const first = savingsPlan({
      id: 'sp-a',
      arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-a',
    });
    const second = savingsPlan({
      id: 'sp-b',
      arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-b',
    });

    const chart = savingsPlansUtilizationChart(
      [first, second],
      savingsPlanUtilizationByArn([
        savingsPlansUtilizationDetail({ arn: first.arn, utilizationPercentage: 60 }),
        savingsPlansUtilizationDetail({ arn: second.arn, utilizationPercentage: 70 }),
      ]),
    );

    expect(chart.categories).toEqual(['Compute m5 #1', 'Compute m5 #2']);
  });

  it('使用率の詳細が無いプランは含めない', () => {
    const withDetail = savingsPlan();
    const withoutDetail = savingsPlan({
      id: 'sp-2',
      arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-2',
    });

    const chart = savingsPlansUtilizationChart(
      [withDetail, withoutDetail],
      savingsPlanUtilizationByArn([
        savingsPlansUtilizationDetail({ arn: withDetail.arn, utilizationPercentage: 70 }),
      ]),
    );

    expect(chart).toEqual({ categories: ['Compute m5 #1'], used: [70], unused: [30] });
  });

  it('購入済みの一覧に無い ARN の詳細は無視する', () => {
    const plan = savingsPlan();

    const chart = savingsPlansUtilizationChart(
      [plan],
      savingsPlanUtilizationByArn([
        savingsPlansUtilizationDetail({ arn: plan.arn, utilizationPercentage: 50 }),
        savingsPlansUtilizationDetail({
          arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-unknown',
          utilizationPercentage: 100,
        }),
      ]),
    );

    expect(chart).toEqual({ categories: ['Compute m5 #1'], used: [50], unused: [50] });
  });

  it('使用率の詳細が空のときは空の配列を返す', () => {
    expect(savingsPlansUtilizationChart([savingsPlan()], savingsPlanUtilizationByArn([]))).toEqual({
      categories: [],
      used: [],
      unused: [],
    });
    expect(savingsPlansUtilizationChart([], savingsPlanUtilizationByArn([]))).toEqual({
      categories: [],
      used: [],
      unused: [],
    });
  });

  it('使用率が 100 のとき Unused は 0、0 のときは Used が 0 で Unused が 100 になる', () => {
    const full = savingsPlan({
      id: 'sp-full',
      arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-full',
    });
    const empty = savingsPlan({
      id: 'sp-empty',
      arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-empty',
    });

    const chart = savingsPlansUtilizationChart(
      [full, empty],
      savingsPlanUtilizationByArn([
        savingsPlansUtilizationDetail({ arn: full.arn, utilizationPercentage: 100 }),
        savingsPlansUtilizationDetail({ arn: empty.arn, utilizationPercentage: 0 }),
      ]),
    );

    expect(chart.used).toEqual([100, 0]);
    expect(chart.unused).toEqual([0, 100]);
  });

  it('使用率が 120 のとき Used を 100 に丸め、Unused を 0 にする', () => {
    const plan = savingsPlan();

    const chart = savingsPlansUtilizationChart(
      [plan],
      savingsPlanUtilizationByArn([
        savingsPlansUtilizationDetail({ arn: plan.arn, utilizationPercentage: 120 }),
      ]),
    );

    expect(chart.used).toEqual([100]);
    expect(chart.unused).toEqual([0]);
  });

  it('インスタンスファミリが空のプランは種類だけをラベルにする', () => {
    const plan = savingsPlan({ ec2InstanceFamily: '' });

    const chart = savingsPlansUtilizationChart(
      [plan],
      savingsPlanUtilizationByArn([
        savingsPlansUtilizationDetail({ arn: plan.arn, utilizationPercentage: 50 }),
      ]),
    );

    expect(chart.categories).toEqual(['Compute #1']);
  });
});

describe('reservationUtilizationChart', () => {
  it('行の順に、インスタンスタイプと連番をラベルにし、Used と Unused を積み上げる', () => {
    const first = reservationUtilizationDetail({
      subscriptionId: 's16',
      instanceType: 'm5.large',
      utilizationPercentage: 90,
    });
    const second = reservationUtilizationDetail({
      subscriptionId: 's17',
      instanceType: 'c5.xlarge',
      utilizationPercentage: 80,
    });

    const chart = reservationUtilizationChart([first, second]);

    expect(chart).toEqual({
      categories: ['m5.large #1', 'c5.xlarge #2'],
      used: [90, 80],
      unused: [10, 20],
    });
  });

  it('同じインスタンスタイプの RI にも連番を付ける', () => {
    const first = reservationUtilizationDetail({
      subscriptionId: 's16',
      utilizationPercentage: 60,
    });
    const second = reservationUtilizationDetail({
      subscriptionId: 's17',
      utilizationPercentage: 70,
    });

    const chart = reservationUtilizationChart([first, second]);

    expect(chart.categories).toEqual(['m5.large #1', 'm5.large #2']);
  });

  it('使用率が 120 のとき Used を 100 に丸め、Unused を 0 にする', () => {
    const chart = reservationUtilizationChart([
      reservationUtilizationDetail({ utilizationPercentage: 120 }),
    ]);

    expect(chart.used).toEqual([100]);
    expect(chart.unused).toEqual([0]);
  });

  it('使用率が 100 のとき Used を 100、Unused を 0 にする', () => {
    const chart = reservationUtilizationChart([
      reservationUtilizationDetail({ utilizationPercentage: 100 }),
    ]);

    expect(chart.used).toEqual([100]);
    expect(chart.unused).toEqual([0]);
  });

  it('使用率が 0 のとき Used を 0、Unused を 100 にする', () => {
    const chart = reservationUtilizationChart([
      reservationUtilizationDetail({ utilizationPercentage: 0 }),
    ]);

    expect(chart.used).toEqual([0]);
    expect(chart.unused).toEqual([100]);
  });

  it('行が空のときは空の配列を返す', () => {
    expect(reservationUtilizationChart([])).toEqual({ categories: [], used: [], unused: [] });
  });
});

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
