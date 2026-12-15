import { Outlet } from 'react-router'
import { ApiError, useGatewayHealth, useSession } from '../shared/api'
import { ErrorState, Loading, Sidebar } from '../shared/components'

/** The signed in pages: sidebar and content. */
export function AppLayout() {
  const session = useSession()
  const health = useGatewayHealth()

  // The session handler is already on its way to Sign in.
  if (session.error instanceof ApiError && session.error.status === 401) return <Loading />
  // A failed refetch keeps the page, so open dialogs and forms are not lost.
  if (!session.data) {
    if (session.isError) return <ErrorState error={session.error} onRetry={() => void session.refetch()} />
    return <Loading />
  }

  return (
    // The sidebar stacks above the content when the window is narrow.
    <div className="flex min-h-screen flex-wrap">
      <div className="max-w-full flex-[1_1_232px]">
        <Sidebar status={health} />
      </div>
      <main className="box-border flex min-w-0 flex-[999_1_560px] flex-col gap-6 px-4 pt-7 pb-12 sm:px-9">
        <Outlet />
      </main>
    </div>
  )
}
