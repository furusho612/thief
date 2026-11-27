// useRowSelection はリソース一覧の行チェックボックス (DataTable の selection) の状態を持つ。
// 選択数は現在の一覧に存在する行だけで数えるため、取得結果から消えた行の id は
// 集合に残っていても表示に影響させない。
import { useCallback, useMemo, useState } from 'react';
import type { DataTableSelection } from '../components/tables/selection';

export interface RowSelectionResult<T extends { id: string }> {
  selection: DataTableSelection<T>;
  selectedCount: number;
}

export function useRowSelection<T extends { id: string }>(
  rows: ReadonlyArray<T>,
): RowSelectionResult<T> {
  const [selected, setSelected] = useState<ReadonlySet<string>>(() => new Set<string>());
  const rowIds = useMemo(() => new Set(rows.map((row) => row.id)), [rows]);
  const selectedCount = useMemo(
    () => [...selected].filter((id) => rowIds.has(id)).length,
    [selected, rowIds],
  );
  const isSelectable = useCallback((): boolean => true, []);

  return {
    selection: { selected, onChange: setSelected, isSelectable },
    selectedCount,
  };
}
