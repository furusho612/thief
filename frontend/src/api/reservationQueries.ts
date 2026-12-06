// Reservations ビューの TanStack Query フック。api/queries.ts は 1000 行を超えているため、
// この画面のフックはここに置く。
import { useMutation, useQuery } from '@tanstack/react-query';
import {
  getReservationRecommendations,
  getReservations,
  getSavingsPlans,
  getSavingsPlansRecommendations,
  startSavingsPlansRecommendationGeneration,
  type ReservationQueryOptions,
  type ReservationRecommendationQueryOptions,
  type SavingsPlansRecommendationQueryOptions,
} from './endpoints';
import {
  reservationRecommendationSummaryFromRaw,
  reservationSummaryFromRaw,
  savingsPlansRecommendationGenerationFromRaw,
  savingsPlansRecommendationSummaryFromRaw,
  savingsPlansSummaryFromRaw,
} from '../lib/reservationNormalize';

export function useReservations(
  profile: string,
  region: string,
  opts: ReservationQueryOptions,
  enabled = true,
) {
  return useQuery({
    queryKey: [
      'aws',
      'reservations',
      profile,
      region,
      opts.service,
      opts.startDate,
      opts.endDate,
      opts.granularity,
    ],
    queryFn: async () => reservationSummaryFromRaw(await getReservations(profile, region, opts)),
    enabled: !!profile && !!region && enabled,
  });
}

// Savings Plans はサービスを横断するため、クエリキーに RI の service を含めない。
export function useSavingsPlans(
  profile: string,
  startDate: string,
  endDate: string,
  enabled = true,
) {
  return useQuery({
    queryKey: ['aws', 'savings-plans', profile, startDate, endDate],
    queryFn: async () =>
      savingsPlansSummaryFromRaw(await getSavingsPlans(profile, startDate, endDate)),
    enabled: !!profile && enabled,
  });
}

export function useReservationRecommendations(
  profile: string,
  opts: ReservationRecommendationQueryOptions,
  enabled = true,
) {
  return useQuery({
    queryKey: [
      'aws',
      'reservation-recommendations',
      profile,
      opts.service,
      opts.lookback,
      opts.term,
      opts.payment,
    ],
    queryFn: async () =>
      reservationRecommendationSummaryFromRaw(await getReservationRecommendations(profile, opts)),
    enabled: enabled && !!profile && !!opts.service,
  });
}

export interface SavingsPlansRecommendationsInput {
  profile: string;
  options: SavingsPlansRecommendationQueryOptions;
}

// Savings Plans の推奨は生成が非同期で、初回表示では取得しない。Reload のたびに backend の
// 1 時間キャッシュを破棄して取得する (refresh=true)。生成の成功では invalidate しない。
export function useSavingsPlansRecommendations() {
  return useMutation({
    mutationFn: async ({ profile, options }: SavingsPlansRecommendationsInput) =>
      savingsPlansRecommendationSummaryFromRaw(
        await getSavingsPlansRecommendations(profile, options, true),
      ),
  });
}

export interface SavingsPlansRecommendationGenerationInput {
  profile: string;
  options: SavingsPlansRecommendationQueryOptions;
}

// 生成は非同期。完了予定時刻だけを返し、推奨の取得は Reload に任せる。
export function useStartSavingsPlansRecommendationGeneration() {
  return useMutation({
    mutationFn: async ({ profile, options }: SavingsPlansRecommendationGenerationInput) =>
      savingsPlansRecommendationGenerationFromRaw(
        await startSavingsPlansRecommendationGeneration(profile, options),
      ),
  });
}
