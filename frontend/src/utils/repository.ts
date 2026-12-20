import type { RemoteInfo } from '@/types/api'

const SHORT_COMMIT_LENGTH = 7

/** The last segment of a repository URL without ".git", used as the default project name. */
export function repositoryName(url: string): string {
  const path = url.trim().replace(/[?#].*$/, '').replace(/\/+$/, '')
  return (path.split('/').pop() ?? '').replace(/\.git$/i, '')
}

/** The last segment of a folder path, used as the default project name. */
export function folderName(path: string): string {
  return path.trim().replace(/\/+$/, '').split('/').pop() ?? ''
}

/** A repository URL without the scheme and ".git", for example "github.com/owner/repo". */
export function displayUrl(url: string): string {
  return url.replace(/^https?:\/\//i, '').replace(/\.git$/i, '')
}

export const shortCommit = (commit: string) => commit.slice(0, SHORT_COMMIT_LENGTH)

export function describeRemote(info: RemoteInfo): string {
  return `Connected. Branch ${info.branch} is at commit ${shortCommit(info.commit)}.`
}
