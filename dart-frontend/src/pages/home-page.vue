<script setup lang="ts">
import { getActiveGame } from '@/api/api.ts'
import type { DartGame } from '@/types/dart.dtos.ts'
import { onMounted, type Ref, ref } from 'vue'

const activeGame: Ref<DartGame | null> = ref(null)

onMounted(async () => {
  activeGame.value = await getActiveGame()
})
</script>

<template>
  <div class="flex flex-col gap-12 items-center">
    <RouterLink :to="{ name: 'create-game' }">
      <Button label="Creer une partie" />
    </RouterLink>
    <RouterLink :to="{ name: 'camera-calibration' }">
      <Button label="Calibrer les cameras" />
    </RouterLink>
    <RouterLink :to="{ name: 'game' }">
      <Button label="Regarder la partie active" :disabled="!activeGame" />
    </RouterLink>
  </div>
</template>

<style scoped></style>
