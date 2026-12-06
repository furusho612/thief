// Reservations ビューの表。見出しと文字列の行を受け取り、表の描画だけを担う。
export interface ReservationTableProps {
  title: string;
  headers: string[];
  rows: string[][];
  emptyText: string;
}

export function ReservationTable({ title, headers, rows, emptyText }: ReservationTableProps) {
  return (
    <div className="reservation-section">
      <div className="reservation-section-title">{title}</div>
      {rows.length === 0 ? (
        <div className="empty-hint">{emptyText}</div>
      ) : (
        <div className="reservation-table-wrap">
          <table className="dt reservation-table">
            <thead>
              <tr>
                {headers.map((header) => (
                  <th key={header}>{header}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row, rowIndex) => (
                <tr key={rowIndex}>
                  {row.map((cell, cellIndex) => (
                    <td key={cellIndex}>{cell}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
