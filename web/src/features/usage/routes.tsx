import type { RouteObject } from 'react-router'
import { paths } from '../../shared/paths'
import { UsagePage } from './pages/UsagePage'

export const routes: RouteObject[] = [{ path: paths.usage, element: <UsagePage /> }]
