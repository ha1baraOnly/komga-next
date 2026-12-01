import { Navigate } from 'react-router'

/** The unknown tab is the triage entry point of the duplicate pages workflow. */
export function DuplicatePagesRedirect() {
  return <Navigate to="/admin/duplicate-pages/unknown" replace />
}
