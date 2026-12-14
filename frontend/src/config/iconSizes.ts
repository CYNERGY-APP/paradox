// Icon sizes in px, shared so the same kind of control looks the same everywhere.
export const ICON_SIZE = {
  /** Icon-only buttons: back, delete project, zoom and layout controls. */
  control: 22,
  /** Table rows: delete analysis and the open chevron. */
  row: 20,
  /** Icons inside text buttons such as "New project" and "Run analysis". */
  button: 28,
  /** The confirm button in destructive dialogs, kept quieter than its label. */
  confirm: 19,
  /** Close buttons on side panels, kept quieter than the panel content. */
  dismiss: 16,
  /** Secondary controls in the side-panel file headers. */
  outline: 15,
  /** Breadcrumb separators, which should read as text. */
  crumb: 12,
} as const
