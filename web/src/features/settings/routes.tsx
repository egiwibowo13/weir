import type { RouteObject } from 'react-router'
import { paths } from '../../shared/paths'
import { adminsPath, invitePath } from './paths'
import { AcceptInvitePage } from './pages/AcceptInvitePage'
import { AdminsPage } from './pages/AdminsPage'
import { GeneralPage } from './pages/GeneralPage'

export const routes: RouteObject[] = [
  { path: paths.settings, element: <GeneralPage /> },
  { path: adminsPath, element: <AdminsPage /> },
]

/** Public pages: no sidebar, no session needed. For accepting an admin invite. */
export const publicRoutes: RouteObject[] = [{ path: `${invitePath}/:token`, element: <AcceptInvitePage /> }]
