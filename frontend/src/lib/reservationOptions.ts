// Reservations ビューの購入推奨で選ぶ条件。ラベルは画面の固定文言と同じく英語にする。
export interface ReservationSelectOption {
  value: string;
  label: string;
}

/** 購入推奨の対象期間。空文字は backend の既定値。 */
export const RESERVATION_LOOKBACK_OPTIONS: ReservationSelectOption[] = [
  { value: '', label: 'Default lookback' },
  { value: 'SEVEN_DAYS', label: '7 days' },
  { value: 'THIRTY_DAYS', label: '30 days' },
  { value: 'SIXTY_DAYS', label: '60 days' },
];

/** 購入推奨の予約期間。空文字は backend の既定値。 */
export const RESERVATION_TERM_OPTIONS: ReservationSelectOption[] = [
  { value: '', label: 'Default term' },
  { value: 'ONE_YEAR', label: '1 year' },
  { value: 'THREE_YEARS', label: '3 years' },
];

/** 購入推奨の支払い方式。空文字は backend の既定値。 */
export const RESERVATION_PAYMENT_OPTIONS: ReservationSelectOption[] = [
  { value: '', label: 'Default payment' },
  { value: 'NO_UPFRONT', label: 'No upfront' },
  { value: 'PARTIAL_UPFRONT', label: 'Partial upfront' },
  { value: 'ALL_UPFRONT', label: 'All upfront' },
];

/** Savings Plans の種類。backend で必須のため既定値を置く。 */
export const SAVINGS_PLANS_TYPE_OPTIONS: ReservationSelectOption[] = [
  { value: 'COMPUTE_SP', label: 'Compute' },
  { value: 'EC2_INSTANCE_SP', label: 'EC2 Instance' },
  { value: 'DATABASE_SP', label: 'Database' },
  { value: 'SAGEMAKER_SP', label: 'SageMaker' },
];
