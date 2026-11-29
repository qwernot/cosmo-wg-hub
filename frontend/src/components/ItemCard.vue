<template>
  <div class="wghub-item-card" :class="{ selectable, selected }">
    <div v-if="selectable" class="wghub-item-check" @click.stop="emit('toggle')">
      <el-checkbox :model-value="selected" @change="emit('toggle')" />
    </div>
    <div class="wghub-item-main">
      <div class="wghub-item-head">
        <div class="wghub-item-title">
          <span v-if="status !== undefined" :class="['wghub-dot', status]" />
          <slot name="title">{{ title }}</slot>
        </div>
        <div class="wghub-item-extra">
          <slot name="extra" />
        </div>
      </div>

      <div class="wghub-item-body">
        <slot />
      </div>

      <div v-if="$slots.actions" class="wghub-item-actions">
        <slot name="actions" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    title?: string
    status?: 'ok' | 'warn' | 'off' | 'down'
    selectable?: boolean
    selected?: boolean
  }>(),
  { title: '', status: undefined, selectable: false, selected: false },
)

const emit = defineEmits<{ (e: 'toggle'): void }>()
</script>

<style scoped>
.wghub-item-card {
  display: flex;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--wghub-border);
  border-radius: 10px;
  background: var(--wghub-card);
  margin-bottom: 10px;
}

.wghub-item-card.selected {
  border-color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}

.wghub-item-check {
  padding-top: 2px;
}

.wghub-item-main {
  flex: 1;
  min-width: 0;
}

.wghub-item-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
}

.wghub-item-title {
  font-weight: 600;
  font-size: 14px;
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  word-break: break-word;
}

.wghub-item-extra {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
  justify-content: flex-end;
  flex: 0 0 auto;
}

.wghub-item-body {
  margin-top: 6px;
  font-size: 12.5px;
  color: var(--el-text-color-regular);
  line-height: 1.7;
}

.wghub-item-actions {
  margin-top: 10px;
  padding-top: 8px;
  border-top: 1px dashed var(--el-border-color-lighter);
  display: flex;
  flex-wrap: wrap;
  /* 垂直居中：行里除了按钮还有下拉（自带 top 对齐），不居中的话下拉会显得比按钮高 */
  align-items: center;
  gap: 4px;
}

/* 移动端字段行：标签左、值右，自动换行 */
:deep(.wghub-kv) {
  display: flex;
  gap: 6px;
  align-items: baseline;
}

:deep(.wghub-kv-key) {
  flex: 0 0 auto;
  color: var(--el-text-color-secondary);
}

:deep(.wghub-kv-val) {
  flex: 1;
  min-width: 0;
  word-break: break-all;
}
</style>
