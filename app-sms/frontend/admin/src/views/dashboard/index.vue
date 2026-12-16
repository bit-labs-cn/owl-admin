<script setup lang="ts">
import { useDashboard } from "./useDashboard";

defineOptions({ name: "SmsDashboard" });

const {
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
} = useDashboard();
</script>

<template>
  <div class="main sms-dashboard" v-loading="loading">
    <el-alert
      v-if="loadError"
      type="error"
      :closable="false"
      show-icon
      class="mb-4"
      :title="loadError"
    />
    <el-alert
      v-else-if="warnings.length"
      type="warning"
      :closable="false"
      show-icon
      class="mb-4"
      :title="warnings.join('；')"
    />
    <el-row :gutter="16" class="mb-4">
      <el-col v-for="card in statCards" :key="card.key" :xs="24" :sm="12" :md="8" :xl="4">
        <div class="kpi-card" :style="{ '--accent': card.accent }">
          <div class="kpi-card__icon">
            <el-icon :size="22"><component :is="card.icon" /></el-icon>
          </div>
          <div class="kpi-card__body">
            <div class="kpi-card__title">{{ card.title }}</div>
            <div class="kpi-card__value">{{ card.value }}</div>
            <div class="kpi-card__hint">{{ card.hint }}</div>
          </div>
        </div>
      </el-col>
    </el-row>

    <el-row :gutter="16" class="mb-4">
      <el-col :xs="24" :lg="16">
        <div class="panel">
          <div class="panel__header">
            <div>
              <div class="panel__title">发送趋势</div>
              <div class="panel__subtitle">近 14 天发送量 / 成功 / 失败</div>
            </div>
          </div>
          <div ref="trendChartRef" class="chart chart--lg" />
        </div>
      </el-col>
      <el-col :xs="24" :lg="8">
        <div class="panel">
          <div class="panel__header">
            <div>
              <div class="panel__title">今日状态分布</div>
              <div class="panel__subtitle">送达 · 发送 · 失败 · 处理中</div>
            </div>
          </div>
          <div ref="statusChartRef" class="chart chart--lg" />
        </div>
      </el-col>
    </el-row>

    <el-row :gutter="16" class="mb-4">
      <el-col :xs="24" :lg="8">
        <div class="panel">
          <div class="panel__header">
            <div>
              <div class="panel__title">服务商发送占比</div>
              <div class="panel__subtitle">近 30 天流量结构</div>
            </div>
          </div>
          <div ref="providerPieRef" class="chart" />
        </div>
      </el-col>
      <el-col :xs="24" :lg="8">
        <div class="panel">
          <div class="panel__header">
            <div>
              <div class="panel__title">服务商成败对比</div>
              <div class="panel__subtitle">成功与失败堆叠</div>
            </div>
          </div>
          <div ref="providerBarRef" class="chart" />
        </div>
      </el-col>
      <el-col :xs="24" :lg="8">
        <div class="panel">
          <div class="panel__header">
            <div>
              <div class="panel__title">服务商成功率</div>
              <div class="panel__subtitle">按成功率升序</div>
            </div>
          </div>
          <div ref="rateChartRef" class="chart" />
        </div>
      </el-col>
    </el-row>

    <el-row :gutter="16">
      <el-col :span="24">
        <div class="panel">
          <div class="panel__header">
            <div>
              <div class="panel__title">费用趋势</div>
              <div class="panel__subtitle">近 14 天短信费用变化</div>
            </div>
          </div>
          <div ref="costChartRef" class="chart" />
        </div>
      </el-col>
    </el-row>
  </div>
</template>

<style scoped>
.sms-dashboard {
  --dash-ink: #0f172a;
  --dash-muted: #64748b;
  --dash-line: #e2e8f0;
  --dash-surface: #ffffff;
  --dash-soft: #f8fafc;
  min-height: 100%;
}

.kpi-card {
  display: flex;
  gap: 14px;
  align-items: flex-start;
  min-height: 108px;
  margin-bottom: 16px;
  padding: 18px 16px;
  border-radius: 14px;
  background: var(--dash-surface);
  border: 1px solid var(--dash-line);
  border-left: 4px solid var(--accent);
  box-shadow: 0 8px 20px rgba(15, 23, 42, 0.04);
  transition: transform 0.2s ease, box-shadow 0.2s ease;
}

.kpi-card:hover {
  transform: translateY(-2px);
  box-shadow: 0 14px 28px rgba(15, 23, 42, 0.08);
}

.kpi-card__icon {
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  border-radius: 12px;
  color: var(--accent);
  background: color-mix(in srgb, var(--accent) 12%, white);
  flex-shrink: 0;
}

.kpi-card__title {
  color: var(--dash-muted);
  font-size: 13px;
}

.kpi-card__value {
  margin-top: 4px;
  color: var(--dash-ink);
  font-size: 26px;
  font-weight: 700;
  line-height: 1.15;
  letter-spacing: -0.02em;
}

.kpi-card__hint {
  margin-top: 6px;
  color: #94a3b8;
  font-size: 12px;
}

.panel {
  height: 100%;
  margin-bottom: 16px;
  padding: 18px 18px 8px;
  border-radius: 16px;
  background: var(--dash-surface);
  border: 1px solid var(--dash-line);
  box-shadow: 0 10px 24px rgba(15, 23, 42, 0.04);
}

.panel__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  margin-bottom: 4px;
  padding: 0 4px;
}

.panel__title {
  color: var(--dash-ink);
  font-size: 15px;
  font-weight: 700;
}

.panel__subtitle {
  margin-top: 4px;
  color: var(--dash-muted);
  font-size: 12px;
}

.chart {
  width: 100%;
  height: 300px;
}

.chart--lg {
  height: 360px;
}

.mb-4 {
  margin-bottom: 0;
}

@media (max-width: 768px) {
  .kpi-card__value {
    font-size: 22px;
  }

  .chart,
  .chart--lg {
    height: 280px;
  }
}
</style>
