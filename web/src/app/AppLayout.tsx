import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Outlet, useNavigate } from 'react-router'
import { ApiError, api, errorMessage, unwrap, useGatewayHealth, useOpenAlerts, useSession } from '../shared/api'
import { ErrorState, Loading, Sidebar, SidebarInset, SidebarProvider, SidebarTrigger } from '../shared/components'
import { paths } from '../shared/paths'
import { SetupBanner } from './SetupBanner'

/** The signed in pages: sidebar and content. */
export function AppLayout() {
  const session = useSession()
  const health = useGatewayHealth()
  const alerts = useOpenAlerts()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const signOut = useMutation({
    mutationFn: () => unwrap(api.POST('/admin/v1/auth/logout')),
    onSuccess: async () => {
      // Cached data belongs to the old session. Clear it after the signed in
      // pages are gone, so they do not fetch again.
      await navigate(paths.signIn, { replace: true, flushSync: true })
      queryClient.clear()
    },
  })

  // The session handler is already on its way to Sign in.
  if (session.error instanceof ApiError && session.error.status === 401) return <Loading />
  // A failed refetch keeps the page, so open dialogs and forms are not lost.
  if (!session.data) {
    if (session.isError) return <ErrorState error={session.error} onRetry={() => void session.refetch()} />
    return <Loading />
  }

  return (
    <SidebarProvider>
      <Sidebar
        status={health}
        alerts={alerts.data?.data?.length}
        onSignOut={() => signOut.mutate()}
        signingOut={signOut.isPending}
        signOutError={signOut.error ? errorMessage(signOut.error) : undefined}
      />
      <SidebarInset className="bg-page">
        {/* The menu button shows only when the sidebar is a drawer. */}
        <header className="flex h-12 items-center px-4 md:hidden">
          <SidebarTrigger aria-label="Open menu" />
        </header>
        <main className="box-border flex min-w-0 flex-1 flex-col gap-6 px-4 pt-4 pb-12 sm:px-9 md:pt-7">
          <SetupBanner />
          <Outlet />
        </main>
      </SidebarInset>
    </SidebarProvider>
  )
}
