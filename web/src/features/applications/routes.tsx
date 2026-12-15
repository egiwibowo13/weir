import type { RouteObject } from 'react-router'
import { paths } from '../../shared/paths'
import { ApplicationsPage } from './pages/ApplicationsPage'

export const routes: RouteObject[] = [
  // One route with and without an application, so that the page stays mounted.
  { path: `${paths.applications}/:applicationId?`, element: <ApplicationsPage /> },
]
