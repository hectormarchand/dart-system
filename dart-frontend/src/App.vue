<script setup lang="ts">
import { RouterView } from 'vue-router'
import CalibrationBanner from '@/components/calibration-banner.component.vue'
</script>

<template>
  <CalibrationBanner />
  <main>
    <RouterView />
  </main>
</template>

<style scoped>
main {
  height: 100vh;
}
</style>
