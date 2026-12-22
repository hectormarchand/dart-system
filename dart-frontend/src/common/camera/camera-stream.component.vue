<script setup lang="ts">
import type { PropType } from 'vue'

const props = defineProps({
  camera: {
    type: String as PropType<'left' | 'top' | 'right'>,
    required: true,
  },
})

// MJPEG served by dart-detection itself (proxied by vite in dev, nginx on the Pi).
const cameraStreamUrl = `/stream/${props.camera}`
</script>

<template>
  <img :src="cameraStreamUrl" alt="Camera stream video" class="border-2 border-dashed" />
</template>
