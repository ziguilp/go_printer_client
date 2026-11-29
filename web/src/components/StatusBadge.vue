<script setup lang="ts">
// 任务状态徽章：颜色与中文文案映射
import { computed } from 'vue'

const props = defineProps<{ status: string }>()

const map: Record<string, { cls: string; label: string }> = {
  COMPLETED: { cls: 'green', label: '已完成' },
  FAILED: { cls: 'red', label: '失败' },
  UNKNOWN: { cls: 'yellow', label: '结果未知' },
  CANCELLED: { cls: 'gray', label: '已取消' },
  RECEIVED: { cls: 'blue', label: '已接收' },
  QUEUED: { cls: 'blue', label: '排队中' },
  PRINTING: { cls: 'blue', label: '打印中' },
  SUBMITTED: { cls: 'blue', label: '已提交' },
}

const info = computed(() => map[props.status] || { cls: 'gray', label: props.status || '—' })
</script>

<template>
  <span class="badge" :class="info.cls">{{ info.label }}</span>
</template>