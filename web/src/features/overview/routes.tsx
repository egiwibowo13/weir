import type { RouteObject } from 'react-router'
import { paths } from '../../shared/paths'
import { OverviewPage } from './pages/OverviewPage'

export const routes: RouteObject[] = [{ path: paths.overview, element: <OverviewPage /> }]
