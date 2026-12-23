import { createSharedComposable, useEventSource } from '@vueuse/core'
import { computed, type ComputedRef } from 'vue'
import type { CalibrationStatusDto, DartGame, DartHitDto } from '@/types/dart.dtos.ts'

// Each stream is opened by its first user, shared by the others, and closed
// once no component uses it any more.

function useJsonEventSource<T>(url: string): ComputedRef<T | null> {
  const { data } = useEventSource<[], string>(url, [], { autoReconnect: true })
  // "{}" is the backend's initial event when there is nothing to send yet.
  return computed(() => (data.value && data.value !== '{}' ? (JSON.parse(data.value) as T) : null))
}

/** The active game, pushed on every change. */
export const useActiveGameEvents = createSharedComposable(() =>
  useJsonEventSource<DartGame>('/api/games/stream-current-active'),
)

/** The last dart hit, pushed on every hit. */
export const useDartHitEvents = createSharedComposable(() =>
  useJsonEventSource<DartHitDto>('/api/dart-hit/stream-hits'),
)

/** Which cameras detection has calibrated. */
export const useCalibrationStatus = createSharedComposable(() =>
  useJsonEventSource<CalibrationStatusDto>('/api/calibration/stream'),
)
