import type { RouteObject } from 'react-router'
import { paths } from '../../shared/paths'
import { PoliciesPage } from './pages/PoliciesPage'
import { VersionsPage } from './pages/VersionsPage'

export const routes: RouteObject[] = [
  { path: paths.policies, element: <PoliciesPage /> },
  { path: `${paths.policies}/versions`, element: <VersionsPage /> },
]
