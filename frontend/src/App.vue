<template>
  <div class="aurora-canvas" aria-hidden="true">
    <div class="aurora-orb orb-1"></div>
    <div class="aurora-orb orb-2"></div>
    <div class="aurora-orb orb-3"></div>
    <div class="aurora-orb orb-4"></div>
  </div>
  <div class="app-glass-root">
    <router-view />
  </div>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useRealtime } from '@/stores/realtime'

const realtime = useRealtime()

onMounted(() => {
  realtime.connect()
})
</script>
