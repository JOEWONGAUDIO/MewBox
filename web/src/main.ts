import { createApp } from 'vue'
import App from './App.vue'
import icon from './brand.png'
import './style.css'

// Share the UI's embedded PNG instead of inlining it twice more in the HTML.
for (const rel of ['icon', 'apple-touch-icon']) {
  const link = document.createElement('link')
  link.rel = rel
  link.type = 'image/png'
  link.sizes.add('256x256')
  link.href = icon
  document.head.append(link)
}

createApp(App).mount('#app')
