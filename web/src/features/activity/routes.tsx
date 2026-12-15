import type { RouteObject } from 'react-router'
import { paths } from '../../shared/paths'
import { ActivityPage } from './pages/ActivityPage'

export const routes: RouteObject[] = [
  // One route with and without an event, so that filters and the page stay.
  { path: `${paths.activity}/:eventId?`, element: <ActivityPage /> },
]
