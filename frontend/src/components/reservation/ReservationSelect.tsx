// Reservations ビューの選択欄。<select> にボタンの見た目を借りる箇所なので
// className="btn sm" を直書きする (AGENTS.md の frontend 節の例外)。
import type { ReservationSelectOption } from '../../lib/reservationOptions';

export interface ReservationSelectProps {
  title: string;
  value: string;
  options: ReservationSelectOption[];
  onChange: (value: string) => void;
}

export function ReservationSelect({ title, value, options, onChange }: ReservationSelectProps) {
  return (
    <select
      className="btn sm"
      value={value}
      title={title}
      onChange={(event) => onChange(event.target.value)}
    >
      {options.map((option) => (
        <option key={option.value || 'default'} value={option.value}>
          {option.label}
        </option>
      ))}
    </select>
  );
}
