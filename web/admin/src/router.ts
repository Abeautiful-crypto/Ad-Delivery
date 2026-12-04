import type { AppRoute } from '../../shared/src/router/guard'

export const routes: AppRoute[] = [
  { name: 'platform-overview', path: '/', meta: { roles: ['ADMIN'] } },
  { name: 'audit', path: '/audits', meta: { roles: ['ADMIN'], permissions: ['creative:audit'] } },
  { name: 'contracts', path: '/contracts', meta: { roles: ['ADMIN'] } },
  { name: 'reports', path: '/reports', meta: { roles: ['ADMIN'] } },
]
