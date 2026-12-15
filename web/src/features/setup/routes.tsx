import type { RouteObject } from 'react-router'
import { paths } from '../../shared/paths'
import { SetupPage } from './SetupPage'

/** Public pages: no sidebar, no session needed. */
export const routes: RouteObject[] = [{ path: paths.setup, element: <SetupPage /> }]
