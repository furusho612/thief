// DataTableSelection は DataTable の行のチェックボックス列を外から制御するための props。
// DataTable 本体と、選択状態を持つフックの双方が参照する。
export interface DataTableSelection<T> {
  selected: ReadonlySet<string>;
  onChange: (next: Set<string>) => void;
  // false の行にはチェックボックスを描かない。
  isSelectable: (row: T) => boolean;
}
