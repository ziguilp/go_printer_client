<script setup lang="ts">
// 全局 Toast 渲染宿主
import { toastState } from '../toast'
</script>

<template>
  <div class="toast-host">
    <div v-for="t in toastState.items" :key="t.id" class="toast" :class="t.kind">{{ t.message }}</div>
  </div>
</template>