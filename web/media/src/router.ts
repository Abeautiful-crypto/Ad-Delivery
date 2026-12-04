import type { AppRoute } from '../../shared/src/router/guard'

export const routes: AppRoute[] = [
  { name: 'revenue', path: '/', meta: { roles: ['MEDIA'] } },
  { name: 'slots', path: '/slots', meta: { roles: ['MEDIA'] } },
  { name: 'contract-confirm', path: '/contracts', meta: { roles: ['MEDIA'] } },
]
