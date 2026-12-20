import { request } from './client'
import type { Analysis, GitCredentials, Project, RemoteInfo } from '@/types/api'

export interface GitRemoteInput extends GitCredentials {
  url: string
  branch: string
}

const post = (body: unknown): RequestInit => ({ method: 'POST', body: JSON.stringify(body) })

export const listProjects = () => request<Project[]>('/projects')

export const getProject = (id: number) => request<Project>(`/projects/${id}`)

export const createProject = (name: string, rootPath: string) =>
  request<Project>('/projects', post({ name, root_path: rootPath }))

/** Clones the repository on the backend and registers the clone. An empty name uses the repository name. */
export const createGitProject = (name: string, remote: GitRemoteInput) =>
  request<Project>('/projects/from-git', post({ name, ...remote }))

/** Connects to a repository without cloning it, to check the URL, branch and credentials. */
export const testRemote = (remote: GitRemoteInput) => request<RemoteInfo>('/git/test', post(remote))

/** Tests a Git project's repository. An empty token tests the saved credentials. */
export const testProjectRemote = (id: number, credentials: GitCredentials) =>
  request<RemoteInfo>(`/projects/${id}/repository/test`, post(credentials))

/** Replaces the clone with a fresh copy. A non-empty token replaces the saved credentials once it works. */
export const redownloadProject = (id: number, credentials: GitCredentials) =>
  request<Project>(`/projects/${id}/repository/redownload`, post(credentials))

export const renameProject = (id: number, name: string) =>
  request<Project>(`/projects/${id}`, { method: 'PATCH', body: JSON.stringify({ name }) })

export const deleteProject = (id: number) => request<null>(`/projects/${id}`, { method: 'DELETE' })

export const listAnalyses = (projectId: number) => request<Analysis[]>(`/projects/${projectId}/analyses`)

export const startAnalysis = (projectId: number) =>
  request<Analysis>(`/projects/${projectId}/analyses`, { method: 'POST' })
