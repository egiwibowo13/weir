import type { RouteObject } from 'react-router'
import { paths } from '../../shared/paths'
import { PoliciesPage } from './pages/PoliciesPage'

export const routes: RouteObject[] = [{ path: paths.policies, element: <PoliciesPage /> }]
