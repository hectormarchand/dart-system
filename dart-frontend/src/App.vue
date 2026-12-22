<script setup lang="ts">
import { RouterView } from 'vue-router'
import CalibrationBanner from '@/common/calibration/calibration-banner.component.vue'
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
