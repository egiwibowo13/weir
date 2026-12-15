import type { QueryClient } from '@tanstack/react-query'
import type { createBrowserRouter } from 'react-router'
import { sessionQueryKey, setSessionHandlers } from '../shared/api'
import { paths } from '../shared/paths'
import { appRouteId } from './router'

/** Sends a signed out admin to Sign in and keeps the CSRF token current. */
export function connectSession(router: ReturnType<typeof createBrowserRouter>, queryClient: QueryClient) {
  setSessionHandlers({
    onUnauthorized() {
      // Public pages stay where they are. Sign in is checked by path too, so it
      // cannot redirect to itself while no feature serves it.
      const signedInPage = router.state.matches.some((match) => match.route.id === appRouteId)
      if (!signedInPage || router.state.location.pathname === paths.signIn) return
      // Cached data belongs to the old session. Clear it after the signed in
      // pages are gone, so they do not fetch again.
      void router.navigate(paths.signIn).then(() => queryClient.clear())
    },
    onStaleToken() {
      void queryClient.invalidateQueries({ queryKey: sessionQueryKey })
    },
  })
}
