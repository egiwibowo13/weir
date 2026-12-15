import type { RouteObject } from 'react-router'
import { paths } from '../../shared/paths'
import { ProvidersPage } from './pages/ProvidersPage'
import { RoutesPage } from './pages/RoutesPage'

export const routes: RouteObject[] = [
  { path: paths.providers, element: <ProvidersPage /> },
  { path: paths.routes, element: <RoutesPage /> },
]
