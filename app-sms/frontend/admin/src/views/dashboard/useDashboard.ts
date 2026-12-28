import { hasPerms } from "@bit-labs.cn/owl-ui/core";
import { SMS_PERMS } from "../../permissions";
import { nextTick, onMounted, onUnmounted, reactive, ref } from "vue";
import * as echarts from "echarts";
import { smsDashboardAPI } from "../../api/sms/dashboard";
import { pickData } from "../../utils/page";
import type {
  SmsDashboardData,
  SmsDailyStat,
  SmsProviderStat,
  SmsStatusItem
} from "../../api/sms/dashboard";
import { applyDashboardStats, createStatCards, fillDailyStats } from "./types";

function chartColors() {
  const style = getComputedStyle(document.documentElement);
  const read = (key: string) => style.getPropertyValue("--el-" + key).trim();
  return {
    primary: read("color-primary"),
    success: read("color-success"),
    danger: read("color-danger"),
    warning: read("color-warning"),
    label: read("text-color-regular"),
    muted: read("text-color-secondary"),
    line: read("border-color-lighter")
  };
}

export function useDashboard() {
  let colors = chartColors();
  let snapshot: SmsDashboardData | undefined;
  const observer = new MutationObserver(() => {
    colors = chartColors();
    if (snapshot) renderCharts(snapshot);
  });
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
      color: [
        colors.primary,
        colors.success,
        colors.danger,
        "#0891b2",
        colors.warning,
        "#7c3aed",
        colors.muted
      ],
      tooltip: { ...baseTooltip(), trigger: "axis" },
      legend: {
        top: 0,
        right: 0,
        icon: "roundRect",
        itemWidth: 12,
        itemHeight: 8,
        textStyle: { color: colors.muted }
      },
      grid: { left: 48, right: 24, top: 40, bottom: 28 },
      xAxis: {
        type: "category",
        data: labels,
        boundaryGap: true,
        axisLine: { lineStyle: { color: colors.line } },
        axisLabel: { color: colors.muted },
        axisTick: { show: false }
      },
      yAxis: {
        type: "value",
        minInterval: 1,
        splitLine: { lineStyle: { color: colors.line, type: "dashed" } },
        axisLabel: { color: colors.muted }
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
              { offset: 0, color: colors.primary },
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
          lineStyle: { width: 3, color: colors.success },
          itemStyle: { color: colors.success },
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
          lineStyle: { width: 2, color: colors.danger },
          itemStyle: { color: colors.danger }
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
      color: [
        "#0891b2",
        colors.primary,
        colors.danger,
        colors.warning,
        colors.muted
      ],
      tooltip: {
        ...baseTooltip(),
        trigger: "item",
        formatter: "{b}: {c} ({d}%)"
      },
      legend: {
        orient: "vertical",
        right: 8,
        top: "middle",
        textStyle: { color: colors.muted }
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
      color: [
        colors.primary,
        colors.success,
        colors.danger,
        "#0891b2",
        colors.warning,
        "#7c3aed",
        colors.muted
      ],
      tooltip: {
        ...baseTooltip(),
        trigger: "item",
        formatter: "{b}<br/>发送 {c} ({d}%)"
      },
      legend: { bottom: 0, textStyle: { color: colors.muted } },
      series: [
        {
          type: "pie",
          radius: ["36%", "64%"],
          center: ["50%", "46%"],
          roseType: "radius",
          itemStyle: { borderRadius: 5, borderColor: "#fff", borderWidth: 2 },
          label: { color: colors.label, formatter: "{b}" },
          data: data.map(d => ({
            name: d.providerCode || "未知",
            value: d.total
          })),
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
      tooltip: {
        ...baseTooltip(),
        trigger: "axis",
        axisPointer: { type: "shadow" }
      },
      legend: {
        top: 0,
        right: 0,
        textStyle: { color: colors.muted }
      },
      grid: { left: 48, right: 16, top: 36, bottom: 28 },
      xAxis: {
        type: "category",
        data: data.map(d => d.providerCode || "未知"),
        axisLabel: { color: colors.muted },
        axisLine: { lineStyle: { color: colors.line } },
        axisTick: { show: false }
      },
      yAxis: {
        type: "value",
        minInterval: 1,
        splitLine: { lineStyle: { color: colors.line, type: "dashed" } },
        axisLabel: { color: colors.muted }
      },
      series: [
        {
          name: "成功",
          type: "bar",
          stack: "total",
          barMaxWidth: 36,
          data: data.map(d => d.success),
          itemStyle: { color: colors.success, borderRadius: [0, 0, 0, 0] }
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
        axisLabel: { color: colors.muted },
        axisLine: { lineStyle: { color: colors.line } },
        axisTick: { show: false }
      },
      yAxis: {
        type: "value",
        splitLine: { lineStyle: { color: colors.line, type: "dashed" } },
        axisLabel: { color: colors.muted, formatter: (v: number) => `¥${v}` }
      },
      series: [
        {
          type: "line",
          smooth: true,
          symbol: "circle",
          symbolSize: 6,
          data: data.map(d => Number(d.cost ?? 0)),
          lineStyle: { width: 3, color: colors.warning },
          itemStyle: { color: colors.warning },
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
        axisLabel: { color: colors.muted, formatter: "{value}%" },
        splitLine: { lineStyle: { color: colors.line, type: "dashed" } }
      },
      yAxis: {
        type: "category",
        data: rows.map(d => d.providerCode || "未知"),
        axisLabel: { color: colors.muted },
        axisTick: { show: false },
        axisLine: { show: false }
      },
      series: [
        {
          type: "bar",
          barMaxWidth: 18,
          data: rows.map(d =>
            d.total ? Number(((d.success / d.total) * 100).toFixed(1)) : 0
          ),
          itemStyle: {
            borderRadius: [0, 8, 8, 0],
            color: new echarts.graphic.LinearGradient(0, 0, 1, 0, [
              { offset: 0, color: "#67e8f9" },
              { offset: 1, color: colors.primary }
            ])
          },
          label: {
            show: true,
            position: "right",
            color: colors.label,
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

  function renderCharts(data: SmsDashboardData) {
    const daily = fillDailyStats(data.dailyStats, 14);
    const providers = data.providerStats ?? [];
    renderTrendChart(daily);
    renderStatusChart(data.statusToday);
    renderCostChart(daily);
    renderProviderPie(providers);
    renderProviderBar(providers);
    renderRateChart(providers);
  }

  async function loadDashboard() {
    if (loading.value || !hasPerms(SMS_PERMS.dashboard.summary)) return;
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
      snapshot = data;
      await nextTick();
      renderCharts(data);
    } catch (err) {
      loadError.value = err instanceof Error ? err.message : "加载短信看板失败";
    } finally {
      loading.value = false;
    }
  }

  onMounted(() => {
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["style", "class"]
    });
    if (hasPerms(SMS_PERMS.dashboard.summary)) void loadDashboard();
    window.addEventListener("resize", handleResize);
  });

  onUnmounted(() => {
    observer.disconnect();
    window.removeEventListener("resize", handleResize);
    trendChart?.dispose();
    statusChart?.dispose();
    pieChart?.dispose();
    barChart?.dispose();
    costChart?.dispose();
    rateChart?.dispose();
  });

  return {
    loadDashboard,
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
