// 対応する要求: FR-33 (AWS の RI と Savings Plans の状況)。
// このファイルが固定する受入基準:
// - Reservations を開くと、EC2 の購入済み RI の件数、カバレッジ率、使用率が表示される。
// - サービスを切り替えると、購入済み RI、カバレッジ、使用率、購入推奨が選んだサービスの値に切り替わる。
// - 購入済み RI の一覧に、種類、数量、状態、開始日、期限、支払い方式が表示される。
// - EC2 の購入済み RI の期限が、API が返す終了日になる。
// - Savings Plans のタブに、購入済みの件数、全体の使用率、サービス別のカバレッジが表示される。
// - Savings Plans は独立したタブに表示し、RI のタブとは排他的に切り替わる。
// - Savings Plans のタブでは RI の取得と購入推奨を取得せず、RI のタブでは Savings Plans を取得しない。
// - RI のタブに、Subscription ID 単位の使用率の表が表示される。
// - RI のタブに、購入済みごとの使用率の積み上げ棒グラフが表示される。
// - RI のタブの使用率の表の先頭の # 列が、グラフの連番と一致する。
// - Savings Plans の購入済み一覧に、使用率の列が表示される。
// - Savings Plans タブに、購入済みごとの使用率の積み上げ棒グラフが表示される。
// - RI の購入推奨に、推奨する購入数、推定月額コスト、推定月額の削減額が表示される。
// - Savings Plans の購入推奨の生成後に、時間あたりのコミットメントと推定月額の削減額が表示される。
// - 既定の終了日が UTC の前日になり、Savings Plans タブを開いたときに取得する。
// - Savings Plans の推奨は初回に取得せず、Reload で refresh=true を送る。
// - SSO のトークンが期限切れのとき、再ログインのバナーが表示される。
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ReservationPanel } from './ReservationPanel';
import * as endpoints from '../api/endpoints';
import { toDateInputValue } from '../lib/dateRange';
import { SSO_TOKEN_EXPIRED_CODE } from '../lib/ssoError';
import { ApiError } from '../types/common';
import type {
  ReservationRecommendationSummaryRaw,
  ReservationSummaryRaw,
  SavingsPlansRecommendationGenerationRaw,
  SavingsPlansRecommendationSummaryRaw,
  SavingsPlansSummaryRaw,
} from '../types/aws';

// echarts-for-react は jsdom (canvas 未実装) では描画に失敗するため、グラフは
// 受け取った系列を data 属性へ出すダミーに置き換える。サービス切替でチャート用の
// データが変わることを固定するために props を保持する。
vi.mock('../components/charts/TimeseriesChart', () => ({
  TimeseriesChart: (props: { series: unknown }) => (
    <div data-testid="timeseries-chart-stub" data-series={JSON.stringify(props.series)} />
  ),
}));

// ReservationUtilizationChart も echarts-for-react に依存するため、受け取ったカテゴリと
// 系列を data 属性へ出すダミーに置き換える。
vi.mock('../components/charts/ReservationUtilizationChart', () => ({
  ReservationUtilizationChart: (props: {
    categories: string[];
    used: number[];
    unused: number[];
  }) => (
    <div
      data-testid="utilization-chart-stub"
      data-categories={JSON.stringify(props.categories)}
      data-used={JSON.stringify(props.used)}
      data-unused={JSON.stringify(props.unused)}
    />
  ),
}));

function reservationRaw(
  service: string,
  overrides: Partial<ReservationSummaryRaw> = {},
): ReservationSummaryRaw {
  return {
    start_time: '2026-11-01',
    end_time: '2026-12-01',
    service,
    coverage: [
      {
        time_period: '2026-11-01',
        coverage_hours_percentage: 50,
        on_demand_hours: 4,
        reserved_hours: 4,
        total_running_hours: 8,
        on_demand_cost: 10,
      },
      {
        time_period: '2026-11-02',
        coverage_hours_percentage: 75,
        on_demand_hours: 2,
        reserved_hours: 6,
        total_running_hours: 8,
        on_demand_cost: 5,
      },
    ],
    utilization: [
      {
        time_period: '2026-11-01',
        utilization_percentage: 80,
        purchased_hours: 6,
        total_actual_hours: 8,
        unused_hours: 2,
        net_ri_savings: 20,
      },
      {
        time_period: '2026-11-02',
        utilization_percentage: 90,
        purchased_hours: 7,
        total_actual_hours: 8,
        unused_hours: 1,
        net_ri_savings: 25,
      },
    ],
    utilization_details: [],
    reserved_instances: [],
    ...overrides,
  };
}

const EC2_RESERVATION = reservationRaw('ec2', {
  utilization_details: [
    {
      subscription_id: 's16',
      instance_type: 'm5.large',
      count: 2,
      scope: 'Region',
      platform: 'Linux/UNIX',
      start_time: '2026-01-01T00:00:00Z',
      end_time: '2027-01-01T00:00:00Z',
      utilization_percentage: 92.5,
      purchased_hours: 100,
      total_actual_hours: 92.5,
      unused_hours: 7.5,
    },
  ],
  reserved_instances: [
    {
      id: 'ri-ec2-1',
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
      usage_price: 0,
      currency: 'USD',
    },
  ],
});

// 同じインスタンスタイプの使用率の詳細が 2 行ある場合。グラフの連番と表の # が同じ順に
// なることを固定するために使う。
const EC2_RESERVATION_SAME_TYPE = reservationRaw('ec2', {
  utilization_details: [
    {
      subscription_id: 's16',
      instance_type: 'm5.large',
      count: 1,
      scope: 'Region',
      platform: 'Linux/UNIX',
      start_time: '2026-01-01T00:00:00Z',
      end_time: '2027-01-01T00:00:00Z',
      utilization_percentage: 80,
      purchased_hours: 100,
      total_actual_hours: 80,
      unused_hours: 20,
    },
    {
      subscription_id: 's17',
      instance_type: 'm5.large',
      count: 1,
      scope: 'Region',
      platform: 'Linux/UNIX',
      start_time: '2026-01-01T00:00:00Z',
      end_time: '2027-01-01T00:00:00Z',
      utilization_percentage: 70,
      purchased_hours: 100,
      total_actual_hours: 70,
      unused_hours: 30,
    },
  ],
});

// RDS は backend が開始日と予約期間から計算した end_time を返す。カバレッジと使用率は
// EC2 と異なる値にして、サービス切替で表示が変わることを固定する。
const RDS_RESERVATION = reservationRaw('rds', {
  coverage: [
    {
      time_period: '2026-11-01',
      coverage_hours_percentage: 30,
      on_demand_hours: 5,
      reserved_hours: 3,
      total_running_hours: 8,
      on_demand_cost: 10,
    },
    {
      time_period: '2026-11-02',
      coverage_hours_percentage: 40,
      on_demand_hours: 4,
      reserved_hours: 4,
      total_running_hours: 8,
      on_demand_cost: 5,
    },
  ],
  utilization: [
    {
      time_period: '2026-11-01',
      utilization_percentage: 50,
      purchased_hours: 6,
      total_actual_hours: 8,
      unused_hours: 2,
      net_ri_savings: 10,
    },
    {
      time_period: '2026-11-02',
      utilization_percentage: 60,
      purchased_hours: 7,
      total_actual_hours: 8,
      unused_hours: 1,
      net_ri_savings: 15,
    },
  ],
  reserved_instances: [
    {
      id: 'ri-rds-1',
      instance_type: 'db.m5.large',
      count: 1,
      state: 'active',
      offering_type: 'All Upfront',
      scope: 'Region',
      platform: 'MySQL',
      multi_az: true,
      start_time: '2026-01-01T00:00:00Z',
      end_time: '2027-01-01T00:00:00Z',
      duration_seconds: 31536000,
      fixed_price: 0,
      usage_price: 0.1,
      currency: 'USD',
    },
  ],
});

const EC2_RECOMMENDATION: ReservationRecommendationSummaryRaw = {
  service: 'ec2',
  currency_code: 'USD',
  total_estimated_monthly_savings_amount: '30',
  total_estimated_monthly_savings_percentage: '23.1',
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

const RDS_RECOMMENDATION: ReservationRecommendationSummaryRaw = {
  service: 'rds',
  currency_code: 'USD',
  total_estimated_monthly_savings_amount: '40',
  total_estimated_monthly_savings_percentage: '18.2',
  recommendations: [
    {
      service: 'rds',
      account_scope: 'Payer',
      lookback_period_in_days: '30',
      payment_option: 'No Upfront',
      term_in_years: '1',
      instance_type: 'db.r5.xlarge',
      recommended_count: '1',
      estimated_monthly_cost: '200',
      estimated_monthly_on_demand_cost: '240',
      estimated_monthly_savings: '40',
      estimated_savings_percentage: '16.7',
      currency_code: 'USD',
    },
  ],
};

const SAVINGS_PLANS: SavingsPlansSummaryRaw = {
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
    {
      service: 'Amazon RDS',
      time_period: '2026-11-01',
      coverage_percentage: 40,
      spend_covered_by_savings_plans: 40,
      on_demand_cost: 30,
      total_cost: 70,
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
      utilization_percentage: 95,
      total_commitment: 300,
      used_commitment: 285,
      unused_commitment: 15,
      net_savings: 30,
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
    {
      id: 'sp-2',
      arn: 'arn:aws:savingsplans::123456789012:savingsplan/sp-2',
      type: 'EC2Instance',
      state: 'active',
      commitment: 0.2,
      currency: 'USD',
      payment_option: 'No Upfront',
      term_seconds: 31536000,
      start_time: '2026-01-01T00:00:00Z',
      end_time: '2027-01-01T00:00:00Z',
      region: 'us-east-1',
      ec2_instance_family: 'c5',
      upfront_payment: 0,
      recurring_payment: 0.2,
      description: 'EC2 Instance Savings Plan',
    },
  ],
};

const SAVINGS_PLANS_RECOMMENDATION: SavingsPlansRecommendationSummaryRaw = {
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

const GENERATION: SavingsPlansRecommendationGenerationRaw = {
  recommendation_id: 'rec-1',
  generation_started_time: '2026-12-06T00:00:00Z',
  estimated_completion_time: '2026-12-06T01:00:00Z',
};

function renderPanel() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <ReservationPanel profile="test-profile" region="ap-northeast-1" />
    </QueryClientProvider>,
  );
}

function statValue(label: string): string {
  const stats = Array.from(document.querySelectorAll('.reservation-summary .stat'));
  const stat = stats.find((element) => element.querySelector('.label')?.textContent === label);
  if (!stat) throw new Error(`stat not found: ${label}`);
  return stat.querySelector('.value')?.textContent ?? '';
}

function sectionByTitle(title: string): HTMLElement {
  const titles = Array.from(document.querySelectorAll('.reservation-section-title'));
  const titleElement = titles.find((element) => element.textContent === title);
  const section = titleElement?.closest('.reservation-section');
  if (!section) throw new Error(`section not found: ${title}`);
  return section as HTMLElement;
}

function tableByTitle(title: string): HTMLElement {
  const table = sectionByTitle(title).querySelector('table.reservation-table');
  if (!table) throw new Error(`table not found: ${title}`);
  return table as HTMLElement;
}

function rowWithCell(table: HTMLElement, text: string): HTMLElement {
  const row = within(table)
    .getAllByRole('row')
    .find((element) => within(element).queryByText(text) !== null);
  if (!row) throw new Error(`row not found: ${text}`);
  return row;
}

interface ChartSeries {
  name: string;
  points: { t: number; v: number }[];
}

function chartSeries(): ChartSeries[] {
  const chart = screen.getByTestId('timeseries-chart-stub');
  return JSON.parse(chart.getAttribute('data-series') ?? '[]') as ChartSeries[];
}

describe('ReservationPanel', () => {
  beforeEach(() => {
    vi.spyOn(endpoints, 'getReservations').mockResolvedValue(EC2_RESERVATION);
    vi.spyOn(endpoints, 'getReservationRecommendations').mockResolvedValue(EC2_RECOMMENDATION);
    vi.spyOn(endpoints, 'getSavingsPlans').mockResolvedValue(SAVINGS_PLANS);
    vi.spyOn(endpoints, 'getSavingsPlansRecommendations').mockResolvedValue(
      SAVINGS_PLANS_RECOMMENDATION,
    );
    vi.spyOn(endpoints, 'startSavingsPlansRecommendationGeneration').mockResolvedValue(GENERATION);
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('初期表示で EC2 の購入済み RI の件数、カバレッジ率、使用率、一覧、購入推奨を表示する', async () => {
    renderPanel();

    await waitFor(() => expect(statValue('Purchased RIs')).toBe('1'));
    // EC2 の fixture は count: 2 のレコードが 1 件なので、Purchased RIs は 1 になる。
    // 件数は購入レコード数で、数量 (count) の合計ではない。
    expect(statValue('Purchased RIs')).toBe('1');
    expect(statValue('Coverage')).toBe('75.0%');
    expect(statValue('Utilization')).toBe('90.0%');

    const purchased = tableByTitle('Purchased reserved instances');
    expect(
      within(purchased)
        .getAllByRole('columnheader')
        .map((element) => element.textContent),
    ).toEqual(['Type', 'Count', 'State', 'Start', 'Expiry', 'Payment']);

    const purchasedRow = rowWithCell(purchased, 'm5.large');
    expect(
      within(purchasedRow)
        .getAllByRole('cell')
        .map((element) => element.textContent),
    ).toEqual([
      'm5.large',
      '2',
      'active',
      new Date('2026-01-01T00:00:00Z').toLocaleString(),
      new Date('2027-01-01T00:00:00Z').toLocaleString(),
      'All Upfront',
    ]);

    await waitFor(() => expect(screen.getByText('c5.large')).toBeInTheDocument());
    const recommendations = tableByTitle('RI purchase recommendations');
    const recommendationRow = rowWithCell(recommendations, 'c5.large');
    expect(
      within(recommendationRow)
        .getAllByRole('cell')
        .map((element) => element.textContent),
    ).toEqual(['c5.large', '2', '100.00', '30.00']);
  });

  it('サービスを切り替えるとカバレッジ、使用率、チャート、購入済み RI、購入推奨が RDS の値になる', async () => {
    vi.mocked(endpoints.getReservations).mockImplementation(async (_profile, _region, opts) =>
      opts.service === 'rds' ? RDS_RESERVATION : EC2_RESERVATION,
    );
    vi.mocked(endpoints.getReservationRecommendations).mockImplementation(async (_profile, opts) =>
      opts.service === 'rds' ? RDS_RECOMMENDATION : EC2_RECOMMENDATION,
    );
    renderPanel();

    await waitFor(() => expect(statValue('Purchased RIs')).toBe('1'));

    fireEvent.click(screen.getByRole('button', { name: 'RDS' }));

    await waitFor(() => {
      expect(vi.mocked(endpoints.getReservations).mock.calls.at(-1)?.[2]?.service).toBe('rds');
    });
    await waitFor(() => expect(statValue('Coverage')).toBe('40.0%'));
    expect(statValue('Utilization')).toBe('60.0%');
    expect(statValue('Purchased RIs')).toBe('1');

    const series = chartSeries();
    expect(series.map((value) => value.name)).toEqual(['Coverage', 'Utilization']);
    expect(series[0]?.points.at(-1)?.v).toBe(40);
    expect(series[1]?.points.at(-1)?.v).toBe(60);

    const purchased = tableByTitle('Purchased reserved instances');
    const purchasedRow = rowWithCell(purchased, 'db.m5.large');
    expect(within(purchasedRow).getAllByRole('cell')[4].textContent).toBe(
      new Date('2027-01-01T00:00:00Z').toLocaleString(),
    );

    await waitFor(() => {
      expect(
        vi.mocked(endpoints.getReservationRecommendations).mock.calls.at(-1)?.[1]?.service,
      ).toBe('rds');
    });
    await waitFor(() => expect(screen.getByText('db.r5.xlarge')).toBeInTheDocument());
    const recommendations = tableByTitle('RI purchase recommendations');
    expect(
      within(rowWithCell(recommendations, 'db.r5.xlarge'))
        .getAllByRole('cell')
        .map((element) => element.textContent),
    ).toEqual(['db.r5.xlarge', '1', '200.00', '40.00']);
  });

  it('RI のタブに Subscription ID 単位の使用率の表を表示する', async () => {
    renderPanel();

    await waitFor(() => expect(screen.getByText('s16')).toBeInTheDocument());

    const table = tableByTitle('RI utilization by subscription');
    expect(
      within(table)
        .getAllByRole('columnheader')
        .map((element) => element.textContent),
    ).toEqual([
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
    ]);

    expect(
      within(rowWithCell(table, 's16'))
        .getAllByRole('cell')
        .map((element) => element.textContent),
    ).toEqual([
      '#1',
      's16',
      'm5.large',
      '2',
      'Region',
      'Linux/UNIX',
      new Date('2026-01-01T00:00:00Z').toLocaleString(),
      new Date('2027-01-01T00:00:00Z').toLocaleString(),
      '92.5%',
      '100.00',
      '92.50',
      '7.50',
    ]);
  });

  it('RI タブに、購入済みごとの使用率の積み上げ棒グラフを表示し、使用率の表の番号と一致させる', async () => {
    renderPanel();

    await waitFor(() => expect(screen.getByText('s16')).toBeInTheDocument());
    expect(screen.getByText('Utilization by Reserved Instance')).toBeInTheDocument();

    const chart = screen.getByTestId('utilization-chart-stub');
    // 使用率の詳細の全行を使い、カテゴリはインスタンスタイプと連番にする。
    const categories = JSON.parse(chart.getAttribute('data-categories') ?? '[]') as string[];
    expect(categories).toEqual(['m5.large #1']);
    expect(JSON.parse(chart.getAttribute('data-used') ?? '[]')).toEqual([92.5]);
    expect(JSON.parse(chart.getAttribute('data-unused') ?? '[]')).toEqual([7.5]);

    // 使用率の表の先頭の # 列は、グラフのカテゴリの連番と同じ RI を指す。
    const utilization = tableByTitle('RI utilization by subscription');
    expect(within(rowWithCell(utilization, 's16')).getAllByRole('cell')[0].textContent).toBe('#1');

    // 購入済み RI の一覧は使用率の詳細とは別の配列なので、インスタンスタイプに連番を付けない。
    const purchased = tableByTitle('Purchased reserved instances');
    expect(within(rowWithCell(purchased, 'm5.large')).getAllByRole('cell')[0].textContent).toBe(
      'm5.large',
    );
    expect(within(purchased).queryByText('m5.large #1')).not.toBeInTheDocument();
  });

  it('同じインスタンスタイプの使用率の詳細が 2 行あるとき、グラフの連番と表の # が同じ順になる', async () => {
    vi.mocked(endpoints.getReservations).mockResolvedValue(EC2_RESERVATION_SAME_TYPE);
    renderPanel();

    await waitFor(() => expect(screen.getByText('s16')).toBeInTheDocument());

    const chart = screen.getByTestId('utilization-chart-stub');
    expect(JSON.parse(chart.getAttribute('data-categories') ?? '[]')).toEqual([
      'm5.large #1',
      'm5.large #2',
    ]);
    expect(JSON.parse(chart.getAttribute('data-used') ?? '[]')).toEqual([80, 70]);

    const table = tableByTitle('RI utilization by subscription');
    const dataRows = within(table).getAllByRole('row').slice(1);
    expect(dataRows.map((row) => within(row).getAllByRole('cell')[0].textContent)).toEqual([
      '#1',
      '#2',
    ]);
    expect(dataRows.map((row) => within(row).getAllByRole('cell')[1].textContent)).toEqual([
      's16',
      's17',
    ]);
  });

  it('Savings Plans タブは RI を表示せず取得せず、RI のタブは Savings Plans を取得しない', async () => {
    renderPanel();

    await waitFor(() => expect(statValue('Purchased RIs')).toBe('1'));
    expect(endpoints.getSavingsPlans).not.toHaveBeenCalled();
    expect(screen.queryByText('Purchased Savings Plans')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Savings Plans' }));
    await waitFor(() => expect(statValue('Purchased Savings Plans')).toBe('2'));
    expect(screen.queryByText('m5.large')).not.toBeInTheDocument();
    expect(screen.queryByText('Purchased reserved instances')).not.toBeInTheDocument();
    expect(screen.queryByText('RI recommendation options')).not.toBeInTheDocument();
    expect(endpoints.getReservations).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: 'EC2' }));
    await waitFor(() => expect(statValue('Purchased RIs')).toBe('1'));
    expect(screen.queryByText('Purchased Savings Plans')).not.toBeInTheDocument();
    expect(endpoints.getSavingsPlans).toHaveBeenCalledTimes(1);
  });

  it('Savings Plans タブを選んでいる間は RI の購入推奨を取得しない', async () => {
    renderPanel();

    await waitFor(() => expect(endpoints.getReservationRecommendations).toHaveBeenCalled());
    const callsBeforeSwitch = vi.mocked(endpoints.getReservationRecommendations).mock.calls.length;

    fireEvent.click(screen.getByRole('button', { name: 'Savings Plans' }));
    await waitFor(() => expect(statValue('Purchased Savings Plans')).toBe('2'));

    expect(endpoints.getReservationRecommendations).toHaveBeenCalledTimes(callsBeforeSwitch);
    expect(endpoints.getSavingsPlansRecommendations).not.toHaveBeenCalled();
  });

  it('Savings Plans の購入済み一覧に使用率の列を表示し、使用率の無い行は - にする', async () => {
    renderPanel();

    fireEvent.click(screen.getByRole('button', { name: 'Savings Plans' }));
    await waitFor(() => expect(screen.getByText('EC2Instance #2')).toBeInTheDocument());

    const table = tableByTitle('Purchased Savings Plans');
    expect(
      within(table)
        .getAllByRole('columnheader')
        .map((element) => element.textContent),
    ).toEqual(['Type', 'Commitment', 'State', 'Payment', 'Start', 'Expiry', 'Utilization']);

    expect(
      within(rowWithCell(table, 'Compute #1'))
        .getAllByRole('cell')
        .map((element) => element.textContent),
    ).toEqual([
      'Compute #1',
      '0.42',
      'active',
      'No Upfront',
      new Date('2026-01-01T00:00:00Z').toLocaleString(),
      new Date('2027-01-01T00:00:00Z').toLocaleString(),
      '95.0%',
    ]);

    expect(within(rowWithCell(table, 'EC2Instance #2')).getAllByRole('cell')[6].textContent).toBe(
      '-',
    );
  });

  it('Savings Plans タブに、購入済みごとの使用率の積み上げ棒グラフを表示する', async () => {
    renderPanel();

    fireEvent.click(screen.getByRole('button', { name: 'Savings Plans' }));
    await waitFor(() => expect(statValue('Purchased Savings Plans')).toBe('2'));
    expect(screen.getByText('Utilization by Savings Plan')).toBeInTheDocument();

    const chart = screen.getByTestId('utilization-chart-stub');
    // 使用率の詳細がある sp-1 だけを含め、詳細が無い sp-2 は含めない。
    expect(JSON.parse(chart.getAttribute('data-categories') ?? '[]')).toEqual(['Compute m5 #1']);
    expect(JSON.parse(chart.getAttribute('data-used') ?? '[]')).toEqual([95]);
    expect(JSON.parse(chart.getAttribute('data-unused') ?? '[]')).toEqual([5]);
  });

  it('Savings Plans タブを選ぶと購入数、全体の使用率、サービス別カバレッジを表示し、初回は推奨を取得しない', async () => {
    renderPanel();

    await waitFor(() => expect(statValue('Purchased RIs')).toBe('1'));
    expect(endpoints.getSavingsPlans).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: 'Savings Plans' }));

    await waitFor(() => expect(statValue('Purchased Savings Plans')).toBe('2'));
    expect(statValue('Overall utilization')).toBe('88.5%');
    expect(endpoints.getSavingsPlansRecommendations).not.toHaveBeenCalled();

    const coverage = tableByTitle('Coverage by service');
    expect(rowWithCell(coverage, 'Amazon EC2')).toBeInTheDocument();
    expect(rowWithCell(coverage, 'Amazon RDS')).toBeInTheDocument();
    expect(
      within(rowWithCell(coverage, 'Amazon EC2'))
        .getAllByRole('cell')
        .map((element) => element.textContent),
    ).toEqual(['Amazon EC2', '55.5%', '20.00', '120.00']);
  });

  it('Savings Plans の取得に渡す終了日が UTC の前日になる', async () => {
    const now = new Date();
    renderPanel();

    fireEvent.click(screen.getByRole('button', { name: 'Savings Plans' }));

    await waitFor(() => expect(endpoints.getSavingsPlans).toHaveBeenCalled());
    const end = vi.mocked(endpoints.getSavingsPlans).mock.calls[0]?.[2] ?? '';
    // 現在時刻から UTC の前日を求める (ローカル日付の前日ではない)。
    const utcYesterday = toDateInputValue(
      new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() - 1)),
    );
    expect(end).toBe(utcYesterday);
  });

  it('購入推奨の生成を要求すると API が呼ばれ、Reload で refresh=true を送って推奨が表示される', async () => {
    renderPanel();

    fireEvent.click(screen.getByRole('button', { name: 'Savings Plans' }));
    await waitFor(() => expect(statValue('Purchased Savings Plans')).toBe('2'));
    expect(endpoints.getSavingsPlansRecommendations).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: 'Generate recommendations' }));

    await waitFor(() =>
      expect(endpoints.startSavingsPlansRecommendationGeneration).toHaveBeenCalledTimes(1),
    );
    expect(vi.mocked(endpoints.startSavingsPlansRecommendationGeneration).mock.calls[0]).toEqual([
      'test-profile',
      { type: 'COMPUTE_SP', lookback: '', term: '', payment: '' },
    ]);

    const completionNote = await screen.findByText(/Estimated completion:/);
    expect(completionNote.textContent).toBe(
      `Estimated completion: ${new Date(GENERATION.estimated_completion_time).toLocaleString()}`,
    );
    // 生成の開始だけでは推奨を取得しない。
    expect(endpoints.getSavingsPlansRecommendations).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: 'Reload' }));

    await waitFor(() => expect(endpoints.getSavingsPlansRecommendations).toHaveBeenCalledTimes(1));
    expect(vi.mocked(endpoints.getSavingsPlansRecommendations).mock.calls[0]).toEqual([
      'test-profile',
      { type: 'COMPUTE_SP', lookback: '', term: '', payment: '' },
      true,
    ]);

    const summaryNote = await screen.findByText(/Hourly commitment:/);
    expect(summaryNote.textContent).toBe(
      'Hourly commitment: 0.42 / Estimated monthly savings: 12.50',
    );

    const recommendations = tableByTitle('Savings Plans purchase recommendations');
    expect(
      within(rowWithCell(recommendations, 'm5'))
        .getAllByRole('cell')
        .map((element) => element.textContent),
    ).toEqual(['m5', '0.42', '12.50']);
  });

  it('Savings Plans の推奨の条件を変えると前回の推奨と生成完了予定を消す', async () => {
    renderPanel();

    fireEvent.click(screen.getByRole('button', { name: 'Savings Plans' }));
    await waitFor(() => expect(statValue('Purchased Savings Plans')).toBe('2'));

    fireEvent.click(screen.getByRole('button', { name: 'Generate recommendations' }));
    await screen.findByText(/Estimated completion:/);

    fireEvent.click(screen.getByRole('button', { name: 'Reload' }));
    await screen.findByText(/Hourly commitment:/);

    fireEvent.change(screen.getByTitle('Savings Plans type'), {
      target: { value: 'EC2_INSTANCE_SP' },
    });

    await waitFor(() => expect(screen.queryByText(/Hourly commitment:/)).not.toBeInTheDocument());
    expect(screen.queryByText(/Estimated completion:/)).not.toBeInTheDocument();
  });

  it('getReservations が 401 SSO_TOKEN_EXPIRED で失敗すると SSOExpiredBanner を表示する', async () => {
    vi.mocked(endpoints.getReservations).mockRejectedValue(
      new ApiError(401, SSO_TOKEN_EXPIRED_CODE, 'the SSO session has expired or is invalid'),
    );

    const { container } = renderPanel();

    await waitFor(() => expect(container.querySelector('.sso-banner')).toBeInTheDocument());
    expect(container.querySelector('.error-banner')).not.toBeInTheDocument();
  });
});
