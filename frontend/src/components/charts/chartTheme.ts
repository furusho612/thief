// ECharts のオプションに渡すテーマ依存の値。ECharts は CSS 変数を解釈しないため、
// styles/tokens.css の値相当を直値で持つ。フォント、軸・凡例の文字色、分割線の色、
// 使用率の棒の色は複数のチャートで共通なので、それぞれのファイルに重複定義すると
// 値の変更漏れが起きる。ここに 1 つだけ置く。

// THEME_TEXT_COLOR は軸・凡例の文字色。
export const THEME_TEXT_COLOR: Record<'dark' | 'light', string> = {
  dark: '#a8a8b0',
  light: '#5c5c66',
};

// CHART_FONT_FAMILY は全チャートで共有するフォント指定。CSS 変数は canvas で
// 解釈されないため、tokens.css の --font-sans と同じ並びを literal で持つ。
export const CHART_FONT_FAMILY =
  'Geist, ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif';

// CHART_SPLIT_LINE は y 軸の分割線の色。
export const CHART_SPLIT_LINE: Record<'dark' | 'light', string> = {
  dark: '#35353c',
  light: '#e4e4e8',
};

// UTILIZATION_COLORS は RI と Savings Plans の使用率の棒の色。Used は緑、Unused はグレーで、
// どちらも背景に対して 3:1 以上のコントラストを持つ。
export const UTILIZATION_COLORS: Record<'dark' | 'light', { used: string; unused: string }> = {
  dark: { used: '#58c184', unused: '#6b7280' },
  light: { used: '#12a66c', unused: '#8e8e99' },
};
