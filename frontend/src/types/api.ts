export type AnalysisStatus = 'pending' | 'running' | 'completed' | 'failed' | 'stopped'
export type DocumentKind = 'core' | 'workflow' | 'skill' | 'other'
export type Modality = 'MUST' | 'MUST_NOT' | 'SHOULD' | 'SHOULD_NOT' | 'MAY'
export type GraphView = 'structure' | 'flow' | 'directives'
/** The analysis page shows one of the graph views or the conflict list. */
export type PageView = GraphView | 'conflicts'
export type ConflictKind = 'opposing_modality' | 'incompatible_actions' | 'temporal_order' | 'precedence'
export type ConflictVerdict = 'conflict' | 'possible'
export const CONFLICT_VERDICTS: ConflictVerdict[] = ['conflict', 'possible']

export const MODALITIES: Modality[] = ['MUST', 'MUST_NOT', 'SHOULD', 'SHOULD_NOT', 'MAY']

export type ProjectSource = 'local' | 'git'

/** Where a Git project was cloned from. The token is never sent back. */
export interface Repository {
  url: string
  branch: string
  /** Empty when the clone follows the remote's default branch. */
  requested_branch: string
  commit: string
  username: string
  has_credentials: boolean
  synced_at: string
}

export interface Project {
  id: number
  name: string
  root_path: string
  created_at: string
  source: ProjectSource
  repository?: Repository
}

/** What a repository connection test reports. */
export interface RemoteInfo {
  default_branch: string
  branch: string
  commit: string
}

export interface GitCredentials {
  username: string
  token: string
}

export interface FolderEntry {
  name: string
  path: string
  hidden: boolean
}

export interface FolderListing {
  path: string
  /** Empty at the filesystem root or at the top of an allowed root. */
  parent: string
  folders: FolderEntry[]
  truncated: boolean
  markdown_files: number
  shortcuts: string[]
}

export interface Analysis {
  id: number
  project_id: number
  status: AnalysisStatus
  extractor: string
  error?: string
  documents_total: number
  sections_total: number
  sections_done: number
  sections_failed: number
  directives_total: number
  conflict_checks_total: number
  conflict_checks_done: number
  conflict_checks_failed: number
  conflicts_total: number
  created_at: string
  finished_at?: string
}

export interface Condition {
  predicate: string
  negated: boolean
}

export interface TemporalConstraint {
  relation: string
  reference: string
}

export interface Directive {
  id: number
  document_id: number
  document_path: string
  section_id: number
  line_start: number
  line_end: number
  quote: string
  quote_verified: boolean
  actor: string
  modality: Modality
  action: string
  conditions: Condition[]
  exceptions: Condition[]
  temporal: TemporalConstraint[]
  scope: string
  priority: string
  confidence: number
}

export interface Conflict {
  id: number
  first_directive_id: number
  second_directive_id: number
  kind: ConflictKind
  verdict: ConflictVerdict
  explanation: string
  resolution: string
  confidence: number
  detector: string
  first?: Directive
  second?: Directive
}

export interface DocumentDetail {
  id: number
  analysis_id: number
  path: string
  kind: DocumentKind
  title: string
  line_count: number
  metadata: Record<string, string>
  content: string
}

export interface GraphElement {
  data: Record<string, unknown> & { id: string; type: string; label?: string }
  classes?: string
}

export interface GraphElements {
  nodes: GraphElement[]
  edges: GraphElement[]
}

export function isFinished(status: AnalysisStatus): boolean {
  return status === 'completed' || status === 'failed' || status === 'stopped'
}
