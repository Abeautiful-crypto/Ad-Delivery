import { mountApp } from '../../shared/src/app'
import { routes } from './router'
import '../../shared/src/ui.css'

const root = document.getElementById('app')
if (!root) throw new Error('#app not found')
mountApp(root, {
  name: 'media',
  title: '媒体端 · 流量与履约',
  defaultUser: 'media_demo',
  prototype: '/prototypes/02_媒体端.html',
  routes,
})
