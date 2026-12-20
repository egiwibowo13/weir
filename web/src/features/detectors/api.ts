import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap, type Schemas } from '../../shared/api'

export type Detector = Schemas['Detector']
export type DetectorPatch = Schemas['DetectorPatch']
export type NewCustomDetector = Schemas['NewCustomDetector']
export type Match = Schemas['Match']

export const queryKeys = {
  list: ['detectors', 'list'] as const,
}

export function useDetectors() {
  return useQuery({
    queryKey: queryKeys.list,
    queryFn: async () => (await unwrap(api.GET('/admin/v1/detectors'))).data,
  })
}

export function useUpdateDetector() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, patch }: { id: string; patch: DetectorPatch }) =>
      unwrap(api.PATCH('/admin/v1/detectors/{detector_id}', { params: { path: { detector_id: id } }, body: patch })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.list }),
  })
}

export function useCreateCustomDetector() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: NewCustomDetector) => unwrap(api.POST('/admin/v1/detectors/custom', { body })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.list }),
  })
}

export function useDeleteCustomDetector() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE('/admin/v1/detectors/custom/{id}', { params: { path: { id } } })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.list }),
  })
}

/** What a detector looks for: one pattern, or a list of words. */
export interface Source {
  pattern?: string
  words?: string[]
}

/** Tries a pattern or a word list on a sample, without saving anything. Offsets are UTF 8 bytes. */
export function useTestDetector(source: Source | null, sample: string) {
  return useQuery({
    queryKey: ['detectors', 'test', source, sample] as const,
    queryFn: async () => (await unwrap(api.POST('/admin/v1/detectors/custom/test', { body: { ...source, sample } }))).matches,
    enabled: source !== null && sample !== '',
    placeholderData: keepPreviousData,
    retry: false,
    staleTime: Infinity,
  })
}
