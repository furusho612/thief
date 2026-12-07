// RI と Savings Plans の使用率の積み上げ棒グラフ。echarts-for-react の ReactECharts を
// ラップする。1 本の棒を Used と Unused で 100% に積む。データ整形は
// lib/reservationAggregate.ts の reservationUtilizationChart と
// savingsPlansUtilizationChart が担い、このコンポーネントは描画だけを行う。
import ReactECharts from 'echarts-for-react';
import { useTweaks } from '../../hooks/useTweaks';
import { formatReservationPercent } from '../../lib/reservationFormat';
import {
  CHART_FONT_FAMILY,
  CHART_SPLIT_LINE,
  THEME_TEXT_COLOR,
  UTILIZATION_COLORS,
} from './chartTheme';

// 積み上げの単位。同じ `stack` 値を持つ系列が 1 本の棒に積み上がる。
const UTILIZATION_STACK = 'utilization';

// カテゴリのラベルがこの長さを超えるときは、隣の棒と重ならないように傾ける。
const LABEL_ROTATION_THRESHOLD = 12;
const LABEL_ROTATION_DEGREE = 30;

// 回転したラベルと下部の凡例が重ならないようにするための下余白。
const GRID_BOTTOM_DEFAULT = 48;
const GRID_BOTTOM_ROTATED = 80;

export interface ReservationUtilizationChartProps {
  categories: string[];
  used: number[];
  unused: number[];
  height?: number;
}

export function ReservationUtilizationChart({
  categories,
  used,
  unused,
  height = 260,
}: ReservationUtilizationChartProps) {
  const { tweaks } = useTweaks();
  const textColor = THEME_TEXT_COLOR[tweaks.theme];
  const colors = UTILIZATION_COLORS[tweaks.theme];

  // カテゴリが空のときは軸だけのグラフを描かない。空の軸は「使用率が 0 だった」と
  // 読めてしまい、データが無いことと区別が付かない。
  if (categories.length === 0) {
    return (
      <div className="empty-hint" style={{ height }}>
        No data
      </div>
    );
  }

  const rotateLabels = categories.some((category) => category.length > LABEL_ROTATION_THRESHOLD);

  const option = {
    backgroundColor: 'transparent',
    textStyle: { color: textColor, fontFamily: CHART_FONT_FAMILY },
    grid: {
      left: 56,
      right: 16,
      top: 32,
      bottom: rotateLabels ? GRID_BOTTOM_ROTATED : GRID_BOTTOM_DEFAULT,
    },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      valueFormatter: (v: number) => formatReservationPercent(v),
    },
    legend: { type: 'scroll', bottom: 0, textStyle: { color: textColor } },
    xAxis: {
      type: 'category',
      data: categories,
      axisLine: { lineStyle: { color: textColor } },
      axisLabel: {
        color: textColor,
        interval: 0,
        rotate: rotateLabels ? LABEL_ROTATION_DEGREE : 0,
      },
    },
    yAxis: {
      type: 'value',
      min: 0,
      max: 100,
      axisLabel: { color: textColor, formatter: (v: number) => formatReservationPercent(v) },
      splitLine: { lineStyle: { color: CHART_SPLIT_LINE[tweaks.theme] } },
    },
    series: [
      {
        name: 'Used',
        type: 'bar',
        stack: UTILIZATION_STACK,
        emphasis: { focus: 'series' },
        itemStyle: { color: colors.used },
        data: used,
      },
      {
        name: 'Unused',
        type: 'bar',
        stack: UTILIZATION_STACK,
        emphasis: { focus: 'series' },
        itemStyle: { color: colors.unused },
        data: unused,
      },
    ],
  };

  return <ReactECharts option={option} style={{ height }} notMerge />;
}
