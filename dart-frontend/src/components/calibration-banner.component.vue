<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useCalibrationStatus } from '@/composables/use-server-events.ts'
import type { CalibrationStatusDto } from '@/types/dart.dtos.ts'

const cameraNames: Record<keyof CalibrationStatusDto, string> = {
  left: 'de gauche',
  top: 'du dessus',
  right: 'de droite',
}

const calibrationStatus = useCalibrationStatus()

const uncalibrated = computed(() => {
  const status = calibrationStatus.value
  if (!status) {
    return []
  }
  return (Object.keys(cameraNames) as (keyof CalibrationStatusDto)[]).filter(
    (camera) => !status[camera],
  )
})

const alertLabel = computed(() => {
  const names = uncalibrated.value
    .map((camera) => cameraNames[camera])
    .join(', ')
    .replace(/, ([^,]*)$/, ' et $1')
  return uncalibrated.value.length > 1
    ? `Caméras ${names} non calibrées`
    : `Caméra ${names} non calibrée`
})

const showCalibrated = ref(false)

// The banner uses the system font: DartFont has no accented letters.

// Green banner only when cameras come back after an alert, not on page load.
watch(uncalibrated, (now, before) => {
  showCalibrated.value = now.length === 0 && before.length > 0
})
</script>

<template>
  <Message
    v-if="uncalibrated.length > 0"
    severity="error"
    class="fixed top-0 inset-x-0 z-50 rounded-none! outline-none! bg-red-600! font-sans"
    :pt="{ text: { class: 'text-white! text-lg' } }"
    role="alert"
  >
    {{ alertLabel }}
  </Message>
  <Message
    v-else-if="showCalibrated"
    severity="success"
    :life="3000"
    class="fixed top-0 inset-x-0 z-50 rounded-none! outline-none! bg-green-600! font-sans"
    :pt="{ text: { class: 'text-white! text-lg' } }"
    role="status"
    @life-end="showCalibrated = false"
  >
    Toutes les caméras sont calibrées.
  </Message>
</template>
