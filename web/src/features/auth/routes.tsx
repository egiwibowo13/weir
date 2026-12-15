import type { RouteObject } from 'react-router'
import { paths } from '../../shared/paths'
import { LoginPage } from './LoginPage'

/** Public pages: no sidebar, no session needed. */
export const routes: RouteObject[] = [{ path: paths.signIn, element: <LoginPage /> }]
