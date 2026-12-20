import { request } from './client'
import type { Analysis, Conflict, Directive, DocumentDetail, GraphElements, GraphView } from '@/types/api'

export const getAnalysis = (id: number) => request<Analysis>(`/analyses/${id}`)

export const deleteAnalysis = (id: number) => request<null>(`/analyses/${id}`, { method: 'DELETE' })

export const cancelAnalysis = (id: number) => request<null>(`/analyses/${id}/cancel`, { method: 'POST' })
/** Extracts the failed sections again and reruns conflict detection. Returns the analysis, now running. */
export const retryAnalysis = (id: number) => request<Analysis>(`/analyses/${id}/retry`, { method: 'POST' })

export const getGraph = (id: number, view: GraphView) =>
  request<GraphElements>(`/analyses/${id}/graph?view=${encodeURIComponent(view)}`)

export const getDirectives = (id: number) => request<Directive[]>(`/analyses/${id}/directives`)

export const getConflicts = (id: number) => request<Conflict[]>(`/analyses/${id}/conflicts`)
export const getDocument = (id: number) => request<DocumentDetail>(`/documents/${id}`)
