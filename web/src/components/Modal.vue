<script setup lang="ts">
// 通用弹窗：遮罩点击关闭
defineProps<{ title: string }>()
const emit = defineEmits<{ (e: 'close'): void }>()
</script>

<template>
  <div class="modal-mask" @click.self="emit('close')">
    <div class="modal" role="dialog" aria-modal="true">
      <div class="modal-head">
        <h2>{{ title }}</h2>
        <button class="modal-close" aria-label="关闭" @click="emit('close')">✕</button>
      </div>
      <slot />
    </div>
  </div>
</template>