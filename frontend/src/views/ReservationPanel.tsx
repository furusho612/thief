// Reservations 専用パネル。ServicePanel (一覧型) ではなく、RI と Savings Plans をタブで
// 切り替え、それぞれの集計と購入推奨を表示する専用の画面として描画する
// (CostExplorerPanel と同じ分岐)。
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type {
  ReservationRecommendationQueryOptions,
  SavingsPlansRecommendationQueryOptions,
} from '../api/endpoints';
import {
  useReservationRecommendations,
  useReservations,
  useSavingsPlans,
  useSavingsPlansRecommendations,
  useStartSavingsPlansRecommendationGeneration,
} from '../api/reservationQueries';
import { SSOExpiredBanner } from '../components/SSOExpiredBanner';
import { Button } from '../components/primitives';
import { ReservationRITab } from '../components/reservation/ReservationRITab';
import { ReservationSavingsPlansSection } from '../components/reservation/ReservationSavingsPlansSection';
import { applyDatePreset, defaultDateRange } from '../lib/dateRange';
import { isSSOExpiredError } from '../lib/ssoError';

export interface ReservationPanelProps {
  profile: string;
  region: string;
}

const RESERVATION_SERVICES = [
  { value: 'ec2', label: 'EC2' },
  { value: 'rds', label: 'RDS' },
  { value: 'elasticache', label: 'ElastiCache' },
  { value: 'opensearch', label: 'OpenSearch' },
  { value: 'savings-plans', label: 'Savings Plans' },
];

const GRANULARITY_OPTIONS = [
  { value: 'DAILY', label: 'Daily' },
  { value: 'MONTHLY', label: 'Monthly' },
];

// 期間ショートカット。CostExplorerPanel と同じく、クリックすると開始/終了日入力を
// 一括で埋める (API 呼び出しは入力された日付の確定値に対して行う)。
const RANGE_PRESETS = [
  { labelKey: 'reservationPanel.presets.last1Week', days: 7 },
  { labelKey: 'reservationPanel.presets.last1Month', days: 30 },
  { labelKey: 'reservationPanel.presets.last3Months', days: 90 },
  { labelKey: 'reservationPanel.presets.last6Months', days: 180 },
];

// Savings Plans の API は終了日に現在日より前の日付を要求するため、終了日を前日に置く。
const RESERVATION_END_OFFSET_DAYS = 1;

const DEFAULT_SAVINGS_PLANS_RECOMMENDATION_OPTIONS: SavingsPlansRecommendationQueryOptions = {
  type: 'COMPUTE_SP',
  lookback: '',
  term: '',
  payment: '',
};

interface ReservationPanelHeaderProps {
  profile: string;
  ssoExpired: boolean;
}

function ReservationPanelHeader({ profile, ssoExpired }: ReservationPanelHeaderProps) {
  return (
    <>
      <div className="toolbar">
        <div className="title">
          <h1>Reservations</h1>
          <span className="subtitle">RI &amp; Savings Plans</span>
        </div>
      </div>
      {ssoExpired && <SSOExpiredBanner profile={profile} />}
    </>
  );
}

interface ReservationServiceSelectorProps {
  service: string;
  onChange: (service: string) => void;
}

function ReservationServiceSelector({ service, onChange }: ReservationServiceSelectorProps) {
  return (
    <div className="reservation-services">
      {RESERVATION_SERVICES.map((option) => (
        <Button
          key={option.value}
          size="sm"
          variant={service === option.value ? 'primary' : 'ghost'}
          onClick={() => onChange(option.value)}
        >
          {option.label}
        </Button>
      ))}
    </div>
  );
}

interface ReservationFilterValues {
  startDate: string;
  endDate: string;
  maxEndDate: string;
  granularity: string;
}

interface ReservationFiltersProps {
  values: ReservationFilterValues;
  onStartDateChange: (value: string) => void;
  onEndDateChange: (value: string) => void;
  onGranularityChange: (value: string) => void;
  onApplyPreset: (days: number) => void;
}

function ReservationFilters({
  values,
  onStartDateChange,
  onEndDateChange,
  onGranularityChange,
  onApplyPreset,
}: ReservationFiltersProps) {
  const { t } = useTranslation('cost');
  return (
    <div className="facets">
      <input
        type="date"
        className="btn sm"
        value={values.startDate}
        max={values.endDate}
        onChange={(event) => onStartDateChange(event.target.value)}
        title="Start date"
      />
      <span style={{ color: 'var(--text-3)' }}>–</span>
      <input
        type="date"
        className="btn sm"
        value={values.endDate}
        min={values.startDate}
        max={values.maxEndDate}
        onChange={(event) => onEndDateChange(event.target.value)}
        title="End date"
      />
      {RANGE_PRESETS.map((preset) => (
        <Button
          key={preset.labelKey}
          size="sm"
          variant="ghost"
          onClick={() => onApplyPreset(preset.days)}
          title={t(preset.labelKey)}
        >
          {t(preset.labelKey)}
        </Button>
      ))}
      <select
        className="btn sm"
        value={values.granularity}
        onChange={(event) => onGranularityChange(event.target.value)}
        title="Granularity"
      >
        {GRANULARITY_OPTIONS.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
    </div>
  );
}

interface ReservationPanelQueriesInput {
  profile: string;
  region: string;
  service: string;
  startDate: string;
  endDate: string;
  granularity: string;
  recommendationLookback: string;
  recommendationTerm: string;
  recommendationPayment: string;
}

// タブに応じて必要なクエリだけを有効にし、SSO 期限切れの判定までまとめる。
function useReservationPanelQueries({
  profile,
  region,
  service,
  startDate,
  endDate,
  granularity,
  recommendationLookback,
  recommendationTerm,
  recommendationPayment,
}: ReservationPanelQueriesInput) {
  const savingsPlansSelected = service === 'savings-plans';
  const recommendationOptions = useMemo<ReservationRecommendationQueryOptions>(
    () => ({
      service,
      lookback: recommendationLookback,
      term: recommendationTerm,
      payment: recommendationPayment,
    }),
    [service, recommendationLookback, recommendationTerm, recommendationPayment],
  );

  const reservations = useReservations(
    profile,
    region,
    {
      service,
      startDate,
      endDate,
      granularity,
    },
    !savingsPlansSelected,
  );
  const reservationRecommendations = useReservationRecommendations(
    profile,
    recommendationOptions,
    !savingsPlansSelected,
  );
  const savingsPlans = useSavingsPlans(profile, startDate, endDate, savingsPlansSelected);
  const savingsPlansRecommendations = useSavingsPlansRecommendations();
  const savingsPlansGeneration = useStartSavingsPlansRecommendationGeneration();

  const ssoExpired =
    isSSOExpiredError(reservations.error) ||
    isSSOExpiredError(reservationRecommendations.error) ||
    isSSOExpiredError(savingsPlans.error) ||
    isSSOExpiredError(savingsPlansRecommendations.error) ||
    isSSOExpiredError(savingsPlansGeneration.error);

  return {
    savingsPlansSelected,
    recommendationOptions,
    reservations,
    reservationRecommendations,
    savingsPlans,
    savingsPlansRecommendations,
    savingsPlansGeneration,
    ssoExpired,
  };
}

export function ReservationPanel({ profile, region }: ReservationPanelProps) {
  // maxEndDate はマウント時の UTC 前日で固定する。日付を跨ぐと上限が古くなるが、
  // 表示中の範囲を勝手に変えないため再計算しない。
  const initialRange = useMemo(() => defaultDateRange(RESERVATION_END_OFFSET_DAYS), []);
  const [service, setService] = useState('ec2');
  const [startDate, setStartDate] = useState(initialRange.start);
  const [endDate, setEndDate] = useState(initialRange.end);
  const [granularity, setGranularity] = useState('DAILY');
  const [recommendationLookback, setRecommendationLookback] = useState('');
  const [recommendationTerm, setRecommendationTerm] = useState('');
  const [recommendationPayment, setRecommendationPayment] = useState('');
  const [savingsPlansOptions, setSavingsPlansOptions] =
    useState<SavingsPlansRecommendationQueryOptions>(DEFAULT_SAVINGS_PLANS_RECOMMENDATION_OPTIONS);

  const {
    savingsPlansSelected,
    recommendationOptions,
    reservations,
    reservationRecommendations,
    savingsPlans,
    savingsPlansRecommendations,
    savingsPlansGeneration,
    ssoExpired,
  } = useReservationPanelQueries({
    profile,
    region,
    service,
    startDate,
    endDate,
    granularity,
    recommendationLookback,
    recommendationTerm,
    recommendationPayment,
  });

  const applyPreset = (days: number) => {
    const range = applyDatePreset(days, RESERVATION_END_OFFSET_DAYS);
    setStartDate(range.start);
    setEndDate(range.end);
  };

  const updateRecommendationOptions = (next: ReservationRecommendationQueryOptions) => {
    setRecommendationLookback(next.lookback);
    setRecommendationTerm(next.term);
    setRecommendationPayment(next.payment);
  };

  // Savings Plans の条件を変えたら、前回の推奨と生成完了予定を消す。古い条件の結果を
  // 新しい条件の結果として見せないため、Reload まで何も表示しない状態に戻す。
  const updateSavingsPlansOptions = (next: SavingsPlansRecommendationQueryOptions) => {
    setSavingsPlansOptions(next);
    savingsPlansRecommendations.reset();
    savingsPlansGeneration.reset();
  };

  return (
    <div className="main reservation-panel">
      <ReservationPanelHeader profile={profile} ssoExpired={ssoExpired} />

      <ReservationServiceSelector service={service} onChange={setService} />

      <ReservationFilters
        values={{
          startDate,
          endDate,
          maxEndDate: initialRange.end,
          granularity,
        }}
        onStartDateChange={setStartDate}
        onEndDateChange={setEndDate}
        onGranularityChange={setGranularity}
        onApplyPreset={applyPreset}
      />

      {savingsPlansSelected ? (
        <ReservationSavingsPlansSection
          profile={profile}
          summary={savingsPlans}
          recommendation={{
            recommendations: savingsPlansRecommendations,
            generation: savingsPlansGeneration,
          }}
          options={savingsPlansOptions}
          onOptionsChange={updateSavingsPlansOptions}
        />
      ) : (
        <ReservationRITab
          reservations={reservations}
          recommendation={reservationRecommendations}
          options={recommendationOptions}
          onOptionsChange={updateRecommendationOptions}
        />
      )}
    </div>
  );
}
