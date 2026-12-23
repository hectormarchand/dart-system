import { createRouter, createWebHistory } from 'vue-router'
import HomePage from '@/pages/home-page.vue'
import CreateGamePage from '@/pages/create-game-page.vue'
import CameraCalibrationPage from '@/pages/camera-calibration-page.vue'
import GamePage from '@/pages/game-page.vue'
import DartboardLayout from '@/layouts/dartboard-layout.vue'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/',
      redirect: '/dartboard/home',
    },
    {
      path: '/dartboard',
      component: DartboardLayout,
      children: [
        {
          path: 'home',
          name: 'home',
          component: HomePage,
        },
        {
          path: 'game',
          name: 'game',
          component: GamePage,
        },
      ],
    },
    {
      path: '/create-game',
      name: 'create-game',
      component: CreateGamePage,
    },
    {
      path: '/camera-calibration',
      name: 'camera-calibration',
      component: CameraCalibrationPage,
    },
  ],
})

export default router
