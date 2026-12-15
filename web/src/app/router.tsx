import type { RouteObject } from 'react-router'
import { routes as activity } from '../features/activity/routes'
import { routes as applications } from '../features/applications/routes'
import { routes as auth } from '../features/auth/routes'
import { routes as catalog } from '../features/catalog/routes'
import { routes as detectors } from '../features/detectors/routes'
import { routes as overview } from '../features/overview/routes'
import { routes as policies } from '../features/policies/routes'
import { publicRoutes as settingsPublic, routes as settings } from '../features/settings/routes'
import { routes as setup } from '../features/setup/routes'
import { routes as usage } from '../features/usage/routes'
import { AppLayout } from './AppLayout'
import { NotFound } from './NotFound'
import { PageError } from './PageError'

/** Id of the route that needs a session. */
export const appRouteId = 'app'

// Every feature is wired here already. A feature task only fills its routes.tsx.
export const routeTree: RouteObject[] = [
  {
    errorElement: <PageError />,
    children: [
      // Public pages, without the sidebar.
      ...auth,
      ...setup,
      ...settingsPublic,
      {
        id: appRouteId,
        element: <AppLayout />,
        children: [
          {
            errorElement: <PageError />,
            children: [
              ...overview,
              ...applications,
              ...catalog,
              ...policies,
              ...detectors,
              ...activity,
              ...usage,
              ...settings,
              { path: '*', element: <NotFound /> },
            ],
          },
        ],
      },
    ],
  },
]
