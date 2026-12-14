import '@mdi/font/css/materialdesignicons.css'
import 'vuetify/styles'
import { createVuetify, type IconSet } from 'vuetify'
import { aliases, mdi } from 'vuetify/iconsets/mdi'
import LottieIcon from '@/components/ui/LottieIcon.vue'

// App icons are animated Lottie files (`lottie:<name>`); MDI stays the default for the
// icons Vuetify draws inside its own components, such as field clear buttons.
const lottie: IconSet = { component: LottieIcon as unknown as IconSet['component'] }

export default createVuetify({
  icons: {
    defaultSet: 'mdi',
    aliases,
    sets: { mdi, lottie },
  },
  // Slate-navy infographic palette: magenta, purple, light/royal blue and lime on dark slate.
  // Buttons use royal blue, not magenta, so they never read as the red "negative" colour.
  // Error stays light enough to read as text; danger is its darker shade for filled buttons.
  theme: {
    defaultTheme: 'dark',
    themes: {
      dark: {
        dark: true,
        colors: {
          background: '#1f2933',
          surface: '#263340',
          'surface-bright': '#3a4a5a',
          'surface-light': '#2f3d4b',
          'surface-variant': '#c4d6e6',
          'on-surface-variant': '#1f2933',
          'on-background': '#e3eaf1',
          'on-surface': '#e3eaf1',
          primary: '#3b6fd1',
          'primary-darken-1': '#2f5fb3',
          secondary: '#8e44c4',
          'secondary-darken-1': '#6a2f99',
          info: '#7fb6e0',
          success: '#a3cf1f',
          warning: '#f5b82e',
          error: '#ff5c6c',
          danger: '#d63a4a',
        },
      },
    },
  },
})
