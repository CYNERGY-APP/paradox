import { request } from './client'
import type { FolderListing } from '@/types/api'

/** Lists the sub-folders of a directory on the backend machine. An empty path starts at the first shortcut. */
export const listFolders = (path = '') =>
  request<FolderListing>(`/folders${path ? `?path=${encodeURIComponent(path)}` : ''}`)
