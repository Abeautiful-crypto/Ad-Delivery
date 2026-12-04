import type { AppRoute } from '../../shared/src/router/guard'

export const routes: AppRoute[] = [
  { name: 'dashboard', path: '/', meta: { roles: ['ADVERTISER'] } },
  { name: 'account', path: '/account', meta: { roles: ['ADVERTISER'] } },
  { name: 'campaigns', path: '/campaigns', meta: { roles: ['ADVERTISER'] } },
  { name: 'contracts', path: '/contracts', meta: { roles: ['ADVERTISER'] } },
]
