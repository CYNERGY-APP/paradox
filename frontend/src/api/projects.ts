import { request } from './client'
import type { Analysis, Project } from '@/types/api'

export const listProjects = () => request<Project[]>('/projects')

export const getProject = (id: number) => request<Project>(`/projects/${id}`)

export const createProject = (name: string, rootPath: string) =>
  request<Project>('/projects', {
    method: 'POST',
    body: JSON.stringify({ name, root_path: rootPath }),
  })

export const renameProject = (id: number, name: string) =>
  request<Project>(`/projects/${id}`, { method: 'PATCH', body: JSON.stringify({ name }) })

export const deleteProject = (id: number) => request<null>(`/projects/${id}`, { method: 'DELETE' })

export const listAnalyses = (projectId: number) => request<Analysis[]>(`/projects/${projectId}/analyses`)

export const startAnalysis = (projectId: number) =>
  request<Analysis>(`/projects/${projectId}/analyses`, { method: 'POST' })
