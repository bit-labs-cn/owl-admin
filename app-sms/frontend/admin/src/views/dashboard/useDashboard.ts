import { nextTick, onMounted, onUnmounted, reactive, ref } from "vue";
import * as echarts from "echarts";
import { smsDashboardAPI } from "../../api/sms/dashboard";
import { pickData } from "../../utils/page";
import type { SmsDashboardData, SmsDailyStat, SmsProviderStat, SmsStatusItem } from "../../api/sms/dashboard";
import { applyDashboardStats, createStatCards, fillDailyStats } from "./types";

const CHART_COLORS = ["#2563eb", "#059669", "#dc2626", "#0891b2", "#d97706", "#7c3aed", "#64748b"];

export function useDashboard() {
  const loading = ref(false);
  const loadError = ref("");
  const warnings = ref<string[]>([]);
  const trendChartRef = ref<HTMLDivElement>();
  const statusChartRef = ref<HTMLDivElement>();
  const providerPieRef = ref<HTMLDivElement>();
  const providerBarRef = ref<HTMLDivElement>();
  const costChartRef = ref<HTMLDivElement>();
  const rateChartRef = ref<HTMLDivElement>();
  const statCards = reactive(createStatCards());

  let trendChart: echarts.ECharts | null = null;
  let statusChart: echarts.ECharts | null = null;
  let pieChart: echarts.ECharts | null = null;
  let barChart: echarts.ECharts | null = null;
  let costChart: echarts.ECharts | null = null;
  let rateChart: echarts.ECharts | null = null;

  function baseTooltip() {
    return {
      backgroundColor: "rgba(15, 23, 42, 0.92)",
      borderWidth: 0,
      textStyle: { color: "#f8fafc", fontSize: 12 }
    };
  }

  function renderTrendChart(data: SmsDailyStat[]) {
    if (!trendChartRef.value) return;
    if (!trendChart) trendChart = echarts.init(trendChartRef.value);
    const labels = data.map(d => d.date.slice(5));
    trendChart.setOption({
      color: CHART_COLORS,
      tooltip: { ...baseTooltip(), trigger: "axis" },
      legend: {
        top: 0,
        right: 0,
        icon: "roundRect",
        itemWidth: 12,
        itemHeight: 8,
        textStyle: { color: "#64748b" }
      },
      grid: { left: 48, right: 24, top: 40, bottom: 28 },
      xAxis: {
        type: "category",
        data: labels,
        boundaryGap: true,
        axisLine: { lineStyle: { color: "#e2e8f0" } },
        axisLabel: { color: "#64748b" },
        axisTick: { show: false }
      },
      yAxis: {
        type: "value",
        minInterval: 1,
        splitLine: { lineStyle: { color: "#f1f5f9", type: "dashed" } },
        axisLabel: { color: "#94a3b8" }
      },
      series: [
        {
          name: "发送量",
          type: "bar",
          barMaxWidth: 28,
          data: data.map(d => d.total),
          itemStyle: {
            borderRadius: [6, 6, 0, 0],
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: "#3b82f6" },
              { offset: 1, color: "#93c5fd" }
            ])
          }
        },
        {
          name: "成功",
          type: "line",
          smooth: true,
          symbol: "circle",
          symbolSize: 7,
          data: data.map(d => d.sent),
          lineStyle: { width: 3, color: "#059669" },
          itemStyle: { color: "#059669" },
          areaStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: "rgba(5, 150, 105, 0.22)" },
              { offset: 1, color: "rgba(5, 150, 105, 0.02)" }
            ])
          }
        },
        {
          name: "失败",
          type: "line",
          smooth: true,
          symbol: "circle",
          symbolSize: 6,
          data: data.map(d => d.failed),
          lineStyle: { width: 2, color: "#dc2626" },
          itemStyle: { color: "#dc2626" }
        }
      ]
    });
  }

  function renderStatusChart(data: SmsStatusItem[] | undefined) {
    if (!statusChartRef.value) return;
    if (!statusChart) statusChart = echarts.init(statusChartRef.value);
    const items = (data ?? []).filter(d => d.count > 0);
    const chartData = items.length
      ? items.map(d => ({ name: d.label, value: d.count }))
      : [{ name: "暂无数据", value: 0 }];
    statusChart.setOption({
      color: ["#0891b2", "#2563eb", "#dc2626", "#d97706", "#94a3b8"],
      tooltip: { ...baseTooltip(), trigger: "item", formatter: "{b}: {c} ({d}%)" },
      legend: {
        orient: "vertical",
        right: 8,
        top: "middle",
        textStyle: { color: "#64748b" }
      },
      series: [
        {
          type: "pie",
          radius: ["48%", "72%"],
          center: ["38%", "50%"],
          avoidLabelOverlap: true,
          itemStyle: { borderRadius: 6, borderColor: "#fff", borderWidth: 2 },
          label: { show: false },
          data: chartData,
          emphasis: {
            itemStyle: { shadowBlur: 12, shadowColor: "rgba(15, 23, 42, 0.18)" }
          }
        }
      ]
    });
  }

  function renderProviderPie(data: SmsProviderStat[]) {
    if (!providerPieRef.value) return;
    if (!pieChart) pieChart = echarts.init(providerPieRef.value);
    pieChart.setOption({
      color: CHART_COLORS,
      tooltip: { ...baseTooltip(), trigger: "item", formatter: "{b}<br/>发送 {c} ({d}%)" },
      legend: { bottom: 0, textStyle: { color: "#64748b" } },
      series: [
        {
          type: "pie",
          radius: ["36%", "64%"],
          center: ["50%", "46%"],
          roseType: "radius",
          itemStyle: { borderRadius: 5, borderColor: "#fff", borderWidth: 2 },
          label: { color: "#475569", formatter: "{b}" },
          data: data.map(d => ({ name: d.providerCode || "未知", value: d.total })),
          emphasis: {
            itemStyle: { shadowBlur: 12, shadowColor: "rgba(15, 23, 42, 0.18)" }
          }
        }
      ]
    });
  }

  function renderProviderBar(data: SmsProviderStat[]) {
    if (!providerBarRef.value) return;
    if (!barChart) barChart = echarts.init(providerBarRef.value);
    barChart.setOption({
      tooltip: { ...baseTooltip(), trigger: "axis", axisPointer: { type: "shadow" } },
      legend: {
        top: 0,
        right: 0,
        textStyle: { color: "#64748b" }
      },
      grid: { left: 48, right: 16, top: 36, bottom: 28 },
      xAxis: {
        type: "category",
        data: data.map(d => d.providerCode || "未知"),
        axisLabel: { color: "#64748b" },
        axisLine: { lineStyle: { color: "#e2e8f0" } },
        axisTick: { show: false }
      },
      yAxis: {
        type: "value",
        minInterval: 1,
        splitLine: { lineStyle: { color: "#f1f5f9", type: "dashed" } },
        axisLabel: { color: "#94a3b8" }
      },
      series: [
        {
          name: "成功",
          type: "bar",
          stack: "total",
          barMaxWidth: 36,
          data: data.map(d => d.success),
          itemStyle: { color: "#059669", borderRadius: [0, 0, 0, 0] }
        },
        {
          name: "失败",
          type: "bar",
          stack: "total",
          barMaxWidth: 36,
          data: data.map(d => d.failed),
          itemStyle: { color: "#f87171", borderRadius: [6, 6, 0, 0] }
        }
      ]
    });
  }

  function renderCostChart(data: SmsDailyStat[]) {
    if (!costChartRef.value) return;
    if (!costChart) costChart = echarts.init(costChartRef.value);
    costChart.setOption({
      tooltip: {
        ...baseTooltip(),
        trigger: "axis",
        valueFormatter: (v: number) => `¥${Number(v).toFixed(2)}`
      },
      grid: { left: 52, right: 20, top: 24, bottom: 28 },
      xAxis: {
        type: "category",
        data: data.map(d => d.date.slice(5)),
        boundaryGap: false,
        axisLabel: { color: "#64748b" },
        axisLine: { lineStyle: { color: "#e2e8f0" } },
        axisTick: { show: false }
      },
      yAxis: {
        type: "value",
        splitLine: { lineStyle: { color: "#f1f5f9", type: "dashed" } },
        axisLabel: { color: "#94a3b8", formatter: (v: number) => `¥${v}` }
      },
      series: [
        {
          type: "line",
          smooth: true,
          symbol: "circle",
          symbolSize: 6,
          data: data.map(d => Number(d.cost ?? 0)),
          lineStyle: { width: 3, color: "#d97706" },
          itemStyle: { color: "#d97706" },
          areaStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: "rgba(217, 119, 6, 0.28)" },
              { offset: 1, color: "rgba(217, 119, 6, 0.02)" }
            ])
          }
        }
      ]
    });
  }

  function renderRateChart(data: SmsProviderStat[]) {
    if (!rateChartRef.value) return;
    if (!rateChart) rateChart = echarts.init(rateChartRef.value);
    const rows = [...data].sort((a, b) => {
      const ra = a.total ? a.success / a.total : 0;
      const rb = b.total ? b.success / b.total : 0;
      return ra - rb;
    });
    rateChart.setOption({
      tooltip: {
        ...baseTooltip(),
        trigger: "axis",
        axisPointer: { type: "shadow" },
        valueFormatter: (v: number) => `${Number(v).toFixed(1)}%`
      },
      grid: { left: 88, right: 36, top: 16, bottom: 20 },
      xAxis: {
        type: "value",
        max: 100,
        axisLabel: { color: "#94a3b8", formatter: "{value}%" },
        splitLine: { lineStyle: { color: "#f1f5f9", type: "dashed" } }
      },
      yAxis: {
        type: "category",
        data: rows.map(d => d.providerCode || "未知"),
        axisLabel: { color: "#64748b" },
        axisTick: { show: false },
        axisLine: { show: false }
      },
      series: [
        {
          type: "bar",
          barMaxWidth: 18,
          data: rows.map(d => (d.total ? Number(((d.success / d.total) * 100).toFixed(1)) : 0)),
          itemStyle: {
            borderRadius: [0, 8, 8, 0],
            color: new echarts.graphic.LinearGradient(0, 0, 1, 0, [
              { offset: 0, color: "#67e8f9" },
              { offset: 1, color: "#2563eb" }
            ])
          },
          label: {
            show: true,
            position: "right",
            color: "#475569",
            formatter: "{c}%"
          }
        }
      ]
    });
  }

  function handleResize() {
    trendChart?.resize();
    statusChart?.resize();
    pieChart?.resize();
    barChart?.resize();
    costChart?.resize();
    rateChart?.resize();
  }

  async function loadDashboard() {
    loading.value = true;
    loadError.value = "";
    warnings.value = [];
    try {
      const res = await smsDashboardAPI.overview();
      const data = pickData<SmsDashboardData>(res);
      if (!data) {
        loadError.value = "看板数据暂不可用";
        return;
      }
      warnings.value = data.warnings ?? [];
      applyDashboardStats(statCards, data);
      const daily = fillDailyStats(data.dailyStats, 14);
      const providers = data.providerStats ?? [];
      await nextTick();
      renderTrendChart(daily);
      renderStatusChart(data.statusToday);
      renderCostChart(daily);
      if (providers.length) {
        renderProviderPie(providers);
        renderProviderBar(providers);
        renderRateChart(providers);
      } else {
        renderProviderPie([]);
        renderProviderBar([]);
        renderRateChart([]);
      }
    } catch (err) {
      loadError.value = err instanceof Error ? err.message : "加载短信看板失败";
    } finally {
      loading.value = false;
    }
  }

  onMounted(() => {
    loadDashboard();
    window.addEventListener("resize", handleResize);
  });

  onUnmounted(() => {
    window.removeEventListener("resize", handleResize);
    trendChart?.dispose();
    statusChart?.dispose();
    pieChart?.dispose();
    barChart?.dispose();
    costChart?.dispose();
    rateChart?.dispose();
  });

  return {
    loading,
    loadError,
    warnings,
    statCards,
    trendChartRef,
    statusChartRef,
    providerPieRef,
    providerBarRef,
    costChartRef,
    rateChartRef
  };
}
