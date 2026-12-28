<script setup lang="ts">
import { SMS_PERMS } from "../../permissions";
import { useDashboard } from "./useDashboard";

defineOptions({ name: "SmsDashboard" });

const {
  loading,
  loadDashboard,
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
  <div
    v-perms="SMS_PERMS.dashboard.summary"
    class="main sms-dashboard"
    v-loading="loading"
  >
    <header class="owl-page-heading">
      <div class="owl-page-intro">
        <h2>短信看板</h2>
      </div>
      <OwlButton
        intent="refresh"
        v-perms="SMS_PERMS.dashboard.summary"
        :loading="loading"
        @click="loadDashboard"
      >
        刷新数据
      </OwlButton>
    </header>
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
    <section class="owl-metrics" aria-label="短信统计">
      <article
        v-for="card in statCards"
        :key="card.key"
        class="owl-metric"
        :style="{ '--accent': card.accent }"
      >
        <span>{{ card.title }}</span>
        <IconifyIconOffline :icon="card.icon" aria-hidden="true" />
        <strong>{{ card.value }}</strong>
        <small>{{ card.hint }}</small>
      </article>
    </section>

    <el-row :gutter="16" class="mb-4">
      <el-col :xs="24" :lg="16">
        <div class="panel">
          <div class="panel__header">
            <div>
              <div class="panel__title">发送趋势</div>
              <div class="panel__subtitle">近 14 天</div>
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
              <div class="panel__subtitle">近 30 天</div>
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
              <div class="panel__subtitle">近 14 天</div>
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
  --dash-ink: var(--el-text-color-primary);
  --dash-muted: var(--el-text-color-secondary);
  min-height: 100%;
}

.panel {
  height: calc(100% - 16px);
  margin-bottom: 16px;
  padding: 18px 18px 8px;
  border-radius: var(--owl-radius-card);
  background: var(--owl-surface);
  box-shadow: var(--owl-edge);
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


  .chart,
  .chart--lg {
    height: 280px;
  }
}
</style>
