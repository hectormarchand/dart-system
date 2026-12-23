import type { CreateDartGameDto, DartGame, PatchGameDto } from '@/types/dart.dtos.ts'

// Plain functions, not composables: REST calls carry no reactive state or lifecycle.

const BASE_URL = '/api'

async function request<T>(method: string, path: string, body?: object): Promise<T | null> {
  try {
    const response = await fetch(BASE_URL + path, {
      method,
      headers: body ? { 'Content-Type': 'application/json' } : undefined,
      body: body ? JSON.stringify(body) : undefined,
    })
    if (!response.ok) {
      throw new Error(`${response.status} ${await response.text()}`)
    }
    return (await response.json()) as T
  } catch (error) {
    console.error(`Error during a ${method} request ${path} :`, error)
    return null
  }
}

/** The game being played, or null when there is none. */
export const getActiveGame = () => request<DartGame>('GET', '/games/current-active')

export const createGame = (dto: CreateDartGameDto) => request<DartGame>('POST', '/games', dto)

export const patchActiveGame = (dto: PatchGameDto) =>
  request<DartGame>('PATCH', '/games/current-active', dto)
