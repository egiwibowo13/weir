import { Link } from 'react-router'
import { buttonClass, EmptyState } from '../shared/components'
import { paths } from '../shared/paths'

export function NotFound() {
  return (
    <EmptyState
      title="Page not found"
      description="This page does not exist"
      action={
        <Link to={paths.overview} className={buttonClass()}>
          Go to Overview
        </Link>
      }
    />
  )
}
