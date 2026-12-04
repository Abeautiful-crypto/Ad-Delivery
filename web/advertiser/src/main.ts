import { mountApp } from '../../shared/src/app'
import { routes } from './router'
import '../../shared/src/ui.css'

const root = document.getElementById('app')
if (!root) throw new Error('#app not found')
mountApp(root, {
  name: 'advertiser',
  title: '广告主端 · 投放管理',
  defaultUser: 'adv_demo',
  prototype: '/prototypes/01_广告主端.html',
  routes,
})
