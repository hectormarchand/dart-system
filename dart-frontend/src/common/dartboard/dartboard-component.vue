<script setup lang="ts">
import { ref, type Ref, watch } from 'vue'
import DartBoardSvg from '@/common/dartboard/dart-board-svg.component.vue'
import * as sse from '@/server-sent-events/server-sent-events.ts'
import DartHitSvg from '@/common/dartboard/dart-hit-svg.component.vue'
import type { DartHitDto } from '@/common/dart.dtos.ts'

// The board SVG is 455 units wide with 1 unit ≈ 1 mm, so mm → % of width.
const MM_TO_PERCENT = 100 / 455

const lastThreeDartHits: Ref<DartHitDto[]> = ref([])

watch(sse.dartHitEvent, (dartHit) => {
  if (!dartHit) {
    return
  }

  lastThreeDartHits.value.push(dartHit)

  while (lastThreeDartHits.value.length > 3) {
    lastThreeDartHits.value.shift()
  }
})

// TODO : add the last three targets into the html template
</script>

<template>
  <div class="dartboard-svg">
    <DartBoardSvg />
    <DartHitSvg
      class="h-6 dart-hit"
      v-for="(dartHit, index) in lastThreeDartHits"
      :key="index"
      :style="{
        left: `${50 + dartHit.x * MM_TO_PERCENT}%`,
        top: `${50 - dartHit.y * MM_TO_PERCENT}%`,
      }"
    />
  </div>
</template>

<style scoped>
.dartboard-svg {
  position: relative;
  height: 80vh;
  width: fit-content;
}

.dart-hit {
  position: absolute;
  transform: translate(-50%, -50%);
  pointer-events: none;
}
</style>
