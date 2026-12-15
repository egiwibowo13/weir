import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { api, unwrap, type Schemas } from '../../shared/api'

export type ActivityEvent = Schemas['Event']
export type EventDetail = Schemas['EventDetail']
export type Detection = Schemas['Detection']

export interface Filters {
  applicationId: string
  dataClass: '' | NonNullable<ActivityEvent['data_class']>
  decision: '' | NonNullable<ActivityEvent['decision']>
  search: string
}

export const noFilters: Filters = { applicationId: '', dataClass: '', decision: '', search: '' }

export const pageSize = 50

function params({ applicationId, dataClass, decision, search }: Filters) {
  return {
    application_id: applicationId || undefined,
    data_class: dataClass || undefined,
    decision: decision || undefined,
    q: search.trim() || undefined,
  }
}

/** One page of events, newest first. The page shown stays while the next one loads. */
export function useEvents(filters: Filters, cursor: string | undefined) {
  const query = { ...params(filters), limit: pageSize, cursor }
  return useQuery({
    queryKey: ['activity', 'events', query],
    queryFn: () => unwrap(api.GET('/admin/v1/events', { params: { query } })),
    placeholderData: keepPreviousData,
  })
}

export function useEvent(id: string) {
  return useQuery({
    queryKey: ['activity', 'event', id],
    queryFn: () => unwrap(api.GET('/admin/v1/events/{id}', { params: { path: { id } } })),
  })
}

export type VerifyResult = Schemas['VerifyResult']

/** Checks the hash chain. One check is shared by the banner and the event details. */
export function useVerify() {
  return useQuery({
    queryKey: ['activity', 'verify'],
    queryFn: () => unwrap(api.POST('/admin/v1/events/verify')),
    staleTime: 60_000,
    retry: false,
    refetchOnWindowFocus: false,
  })
}

/** Names for the application filter. */
export function useApplicationOptions() {
  return useQuery({
    queryKey: ['activity', 'applications'],
    async queryFn() {
      const items: Schemas['Application'][] = []
      let cursor: string | undefined
      do {
        const page = await unwrap(api.GET('/admin/v1/applications', { params: { query: { limit: 200, cursor } } }))
        items.push(...page.data)
        cursor = page.next_cursor ?? undefined
      } while (cursor)
      return items
    },
  })
}

/** Link that downloads every event matching the filters. */
export function exportUrl(filters: Filters) {
  const query = new URLSearchParams()
  for (const [name, value] of Object.entries(params(filters))) {
    if (value) query.set(name, value)
  }
  const search = query.toString()
  return `/admin/v1/events/export.csv${search && `?${search}`}`
}
