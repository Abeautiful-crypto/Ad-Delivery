import { mountApp } from '../../shared/src/app'
import { routes } from './router'
import '../../shared/src/ui.css'

const root = document.getElementById('app')
if (!root) throw new Error('#app not found')
mountApp(root, {
  name: 'admin',
  title: '管理后台 · 广告投放平台',
  defaultUser: 'admin_demo',
  prototype: '/prototypes/03_管理后台.html',
  routes,
})
