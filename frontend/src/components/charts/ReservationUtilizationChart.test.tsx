// 対応する要求: FR-33 (RI と Savings Plans の使用率の表示)。
// このファイルが固定する受入基準:
// - 各棒が Used と Unused の 2 系列の積み上げで、合計が 100% になる。
// - x 軸のラベルが、プランの種類とインスタンスファミリになる。
// - y 軸が 0 から 100% になる。
// - データが無いとき No data を表示する。
import { render } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ReservationUtilizationChart } from './ReservationUtilizationChart';
import { CHART_FONT_FAMILY } from './chartTheme';
import { STORAGE_KEY } from '../../lib/storage';
import { resetTweaksForTest } from '../../hooks/useTweaks';

const captured = vi.hoisted(() => ({ option: {} as Record<string, unknown> }));

vi.mock('echarts-for-react', () => ({
  default: (props: { option: Record<string, unknown> }) => {
    captured.option = props.option;
    return <div data-testid="echarts-stub" />;
  },
}));

interface SeriesOption {
  name: string;
  type: string;
  stack: string;
  data: number[];
}

// useTweaks は localStorage からテーマを復元する。共有ストアを未初期化に戻してから描画する。
function renderChart(categories: string[], used: number[], unused: number[]) {
  localStorage.setItem(STORAGE_KEY, JSON.stringify({ tweaks: { theme: 'light' } }));
  resetTweaksForTest();
  return render(
    <ReservationUtilizationChart categories={categories} used={used} unused={unused} />,
  );
}

describe('ReservationUtilizationChart の option', () => {
  afterEach(() => {
    localStorage.clear();
    resetTweaksForTest();
    captured.option = {};
  });

  it('Used と Unused を同じ stack の棒にして、カテゴリと値をそのまま渡す', () => {
    renderChart(['Compute m5 #1', 'EC2Instance c5 #2'], [90, 100], [10, 0]);

    const series = captured.option.series as SeriesOption[];
    expect(series.map((s) => [s.name, s.type, s.stack, s.data])).toEqual([
      ['Used', 'bar', 'utilization', [90, 100]],
      ['Unused', 'bar', 'utilization', [10, 0]],
    ]);
  });

  it('x 軸をカテゴリ軸にして、種類とインスタンスファミリのラベルを渡す', () => {
    renderChart(['Compute m5 #1'], [90], [10]);

    expect(captured.option.xAxis).toMatchObject({
      type: 'category',
      data: ['Compute m5 #1'],
    });
  });

  it('y 軸を 0 から 100 に固定し、目盛りを表と同じ小数 1 桁の % にする', () => {
    renderChart(['Compute m5 #1'], [90], [10]);

    const yAxis = captured.option.yAxis as {
      type: string;
      min: number;
      max: number;
      axisLabel: { formatter: (v: number) => string };
    };
    expect(yAxis).toMatchObject({ type: 'value', min: 0, max: 100 });
    expect(yAxis.axisLabel.formatter(95)).toBe('95.0%');
  });

  it('ツールチップの値を表と同じ小数 1 桁の % で表示する', () => {
    renderChart(['Compute m5 #1'], [90], [10]);

    const tooltip = captured.option.tooltip as {
      trigger: string;
      valueFormatter: (v: number) => string;
    };
    expect(tooltip.trigger).toBe('axis');
    expect(tooltip.valueFormatter(10)).toBe('10.0%');
  });

  it('13 文字のラベルでは x 軸を回転し、grid.bottom を広げる', () => {
    // 'Compute m5 #1' は 13 文字。
    renderChart(['Compute m5 #1'], [90], [10]);

    const xAxis = captured.option.xAxis as { axisLabel: { rotate: number } };
    expect(xAxis.axisLabel.rotate).toBe(30);
    expect(captured.option.grid).toMatchObject({ bottom: 80 });
  });

  it('短いラベルでは x 軸を回転せず、grid.bottom を既定に戻す', () => {
    renderChart(['Compute #1'], [90], [10]);

    const xAxis = captured.option.xAxis as { axisLabel: { rotate: number } };
    expect(xAxis.axisLabel.rotate).toBe(0);
    expect(captured.option.grid).toMatchObject({ bottom: 48 });
  });

  it('フォントは CSS 変数ではなく canvas が解釈できる literal を使う', () => {
    renderChart(['Compute m5 #1'], [90], [10]);

    const textStyle = captured.option.textStyle as { fontFamily: string };
    expect(textStyle.fontFamily).toBe(CHART_FONT_FAMILY);
    expect(textStyle.fontFamily).not.toContain('var(');
  });

  it('カテゴリが空のときはグラフを描かず No data を出す', () => {
    const { getByText } = renderChart([], [], []);

    expect(getByText('No data')).toBeInTheDocument();
    expect(captured.option).toEqual({});
  });
});
