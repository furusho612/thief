// SelectionCount はリソース一覧で選んだ行の件数を <選択数> / <総数> で表す。
// 1 件も選んでいないときは何も描画せず、表をすっきり保つ。
import { useTranslation } from 'react-i18next';

export interface SelectionCountProps {
  selected: number;
  total: number;
}

export function SelectionCount({ selected, total }: SelectionCountProps) {
  const { t } = useTranslation('app');

  if (selected === 0) return null;

  return (
    <div className="selection-count" role="status">
      {t('dataTable.selectionCount', { selected, total })}
    </div>
  );
}
