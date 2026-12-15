import type { RouteObject } from 'react-router'
import { paths } from '../../shared/paths'
import { DetectorsPage } from './pages/DetectorsPage'

export const routes: RouteObject[] = [{ path: paths.detectors, element: <DetectorsPage /> }]
