import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap, type Schemas } from '../../shared/api'

export type Detector = Schemas['Detector']
export type DetectorPatch = Schemas['DetectorPatch']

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
