// Package domain holds the core types shared across ingestion, extraction, storage and the API.
package domain

import (
	"errors"
	"time"
)

// ErrNotFound is returned by stores and services when a requested entity does not exist.
var ErrNotFound = errors.New("not found")

// ValidationError marks errors caused by invalid client input.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// NewValidationError builds a ValidationError with the given message.
func NewValidationError(message string) error { return &ValidationError{Message: message} }

// ConflictError marks requests that clash with the current state, such as deleting a running analysis.
type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string { return e.Message }

// NewConflictError builds a ConflictError with the given message.
func NewConflictError(message string) error { return &ConflictError{Message: message} }

type AnalysisStatus string

const (
	AnalysisPending   AnalysisStatus = "pending"
	AnalysisRunning   AnalysisStatus = "running"
	AnalysisCompleted AnalysisStatus = "completed"
	AnalysisFailed    AnalysisStatus = "failed"
	AnalysisStopped   AnalysisStatus = "stopped"
)

// Finished reports whether no background work runs for an analysis in this status.
func (s AnalysisStatus) Finished() bool {
	return s == AnalysisCompleted || s == AnalysisFailed || s == AnalysisStopped
}

type DocumentKind string

const (
	KindCore     DocumentKind = "core"
	KindWorkflow DocumentKind = "workflow"
	KindSkill    DocumentKind = "skill"
	KindOther    DocumentKind = "other"
)

type LinkKind string

const (
	LinkMarkdown LinkKind = "link"
	LinkMention  LinkKind = "mention"
)

// Modality is the deontic force of a directive.
type Modality string

const (
	ModalityMust      Modality = "MUST"
	ModalityMustNot   Modality = "MUST_NOT"
	ModalityShould    Modality = "SHOULD"
	ModalityShouldNot Modality = "SHOULD_NOT"
	ModalityMay       Modality = "MAY"
)

// Modalities lists every valid modality in order of strength.
var Modalities = []Modality{ModalityMust, ModalityMustNot, ModalityShould, ModalityShouldNot, ModalityMay}

// TemporalRelation orders a directive relative to another action or event.
type TemporalRelation string

const (
	TemporalBefore      TemporalRelation = "before"
	TemporalAfter       TemporalRelation = "after"
	TemporalUntil       TemporalRelation = "until"
	TemporalDuring      TemporalRelation = "during"
	TemporalImmediately TemporalRelation = "immediately"
	TemporalEvery       TemporalRelation = "every"
)

// TemporalRelations lists every valid temporal relation.
var TemporalRelations = []TemporalRelation{
	TemporalBefore, TemporalAfter, TemporalUntil, TemporalDuring, TemporalImmediately, TemporalEvery,
}

// ConflictKind classifies why two directives cannot both be followed.
type ConflictKind string

const (
	// ConflictOpposingModality: one directive requires, recommends or permits what the other forbids.
	ConflictOpposingModality ConflictKind = "opposing_modality"
	// ConflictIncompatibleActions: different actions that cannot both be carried out.
	ConflictIncompatibleActions ConflictKind = "incompatible_actions"
	// ConflictTemporalOrder: ordering or timing constraints that cannot both hold.
	ConflictTemporalOrder ConflictKind = "temporal_order"
	// ConflictPrecedence: competing claims about which rule overrides which.
	ConflictPrecedence ConflictKind = "precedence"
)

// ConflictKinds lists every valid conflict kind.
var ConflictKinds = []ConflictKind{
	ConflictOpposingModality, ConflictIncompatibleActions, ConflictTemporalOrder, ConflictPrecedence,
}

// ConflictVerdict says whether a conflict always occurs or only in some reachable states.
type ConflictVerdict string

const (
	VerdictConflict ConflictVerdict = "conflict"
	VerdictPossible ConflictVerdict = "possible"
)

// ConflictVerdicts lists every valid verdict.
var ConflictVerdicts = []ConflictVerdict{VerdictConflict, VerdictPossible}

// Conflict is a contradiction between two directives from different documents.
// First and Second are filled in when the conflict is served over the API.
type Conflict struct {
	ID                int64           `json:"id"`
	AnalysisID        int64           `json:"analysis_id"`
	FirstDirectiveID  int64           `json:"first_directive_id"`
	SecondDirectiveID int64           `json:"second_directive_id"`
	Kind              ConflictKind    `json:"kind"`
	Verdict           ConflictVerdict `json:"verdict"`
	Explanation       string          `json:"explanation"`
	Resolution        string          `json:"resolution"`
	Confidence        float64         `json:"confidence"`
	Detector          string          `json:"detector"`
	First             *Directive      `json:"first,omitempty"`
	Second            *Directive      `json:"second,omitempty"`
}

type ProjectSource string

const (
	// SourceLocal is a folder the user registered; Paradox only reads it.
	SourceLocal ProjectSource = "local"
	// SourceGit is a clone Paradox downloaded and manages under its repositories folder.
	SourceGit ProjectSource = "git"
)

type Project struct {
	ID         int64         `json:"id"`
	Name       string        `json:"name"`
	RootPath   string        `json:"root_path"`
	CreatedAt  time.Time     `json:"created_at"`
	Source     ProjectSource `json:"source"`
	Repository *Repository   `json:"repository,omitempty"`
}

// Repository describes where a Git project was cloned from. The token is never part of it.
type Repository struct {
	URL string `json:"url"`
	// Branch is the branch that was cloned. RequestedBranch is empty when the remote default was used.
	Branch          string    `json:"branch"`
	RequestedBranch string    `json:"requested_branch"`
	Commit          string    `json:"commit"`
	Username        string    `json:"username"`
	HasCredentials  bool      `json:"has_credentials"`
	SyncedAt        time.Time `json:"synced_at"`
}

// RepositoryCredentials is the stored login for a Git project, with the token still encrypted.
type RepositoryCredentials struct {
	Username       string
	TokenEncrypted string
}

// FolderListing is one directory level shown by the folder picker.
type FolderListing struct {
	Path string `json:"path"`
	// Parent is empty at the filesystem root or at the top of an allowed root.
	Parent        string        `json:"parent"`
	Folders       []FolderEntry `json:"folders"`
	Truncated     bool          `json:"truncated"`
	MarkdownFiles int           `json:"markdown_files"`
	// Shortcuts are starting points: the allowed roots, or the home folder and the filesystem root.
	Shortcuts []string `json:"shortcuts"`
}

type FolderEntry struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Hidden bool   `json:"hidden"`
}

// Analysis is one snapshot run over a project's files.
type Analysis struct {
	ID              int64          `json:"id"`
	ProjectID       int64          `json:"project_id"`
	Status          AnalysisStatus `json:"status"`
	Extractor       string         `json:"extractor"`
	Error           string         `json:"error,omitempty"`
	DocumentsTotal  int            `json:"documents_total"`
	SectionsTotal   int            `json:"sections_total"`
	SectionsDone    int            `json:"sections_done"`
	SectionsFailed  int            `json:"sections_failed"`
	DirectivesTotal int            `json:"directives_total"`
	// Conflict detection runs after extraction; one check is one detector job.
	ConflictChecksTotal  int        `json:"conflict_checks_total"`
	ConflictChecksDone   int        `json:"conflict_checks_done"`
	ConflictChecksFailed int        `json:"conflict_checks_failed"`
	ConflictsTotal       int        `json:"conflicts_total"`
	CreatedAt            time.Time  `json:"created_at"`
	FinishedAt           *time.Time `json:"finished_at,omitempty"`
}

type Document struct {
	ID          int64             `json:"id"`
	AnalysisID  int64             `json:"analysis_id"`
	Path        string            `json:"path"`
	Kind        DocumentKind      `json:"kind"`
	Title       string            `json:"title"`
	ContentHash string            `json:"content_hash"`
	LineCount   int               `json:"line_count"`
	Metadata    map[string]string `json:"metadata"`
	Content     string            `json:"content,omitempty"`
}

// Section is a heading-delimited block of a document. Content includes the heading line
// and spans LineStart..LineEnd (1-based, inclusive).
type Section struct {
	ID              int64  `json:"id"`
	AnalysisID      int64  `json:"analysis_id"`
	DocumentID      int64  `json:"document_id"`
	ParentID        *int64 `json:"parent_id,omitempty"`
	Heading         string `json:"heading"`
	Level           int    `json:"level"`
	LineStart       int    `json:"line_start"`
	LineEnd         int    `json:"line_end"`
	Content         string `json:"content"`
	ExtractionError string `json:"extraction_error,omitempty"`
}

type DocumentLink struct {
	ID               int64    `json:"id"`
	AnalysisID       int64    `json:"analysis_id"`
	SourceDocumentID int64    `json:"source_document_id"`
	TargetDocumentID int64    `json:"target_document_id"`
	Kind             LinkKind `json:"kind"`
	Line             int      `json:"line"`
}

// Condition is a normalized state predicate, e.g. {workflow_active, false}.
type Condition struct {
	Predicate string `json:"predicate"`
	Negated   bool   `json:"negated"`
}

type TemporalConstraint struct {
	Relation  TemporalRelation `json:"relation"`
	Reference string           `json:"reference"`
}

// Directive is one atomic behavioral rule extracted from natural-language instructions.
type Directive struct {
	ID            int64                `json:"id"`
	AnalysisID    int64                `json:"analysis_id"`
	DocumentID    int64                `json:"document_id"`
	DocumentPath  string               `json:"document_path,omitempty"`
	SectionID     int64                `json:"section_id"`
	LineStart     int                  `json:"line_start"`
	LineEnd       int                  `json:"line_end"`
	Quote         string               `json:"quote"`
	QuoteVerified bool                 `json:"quote_verified"`
	Actor         string               `json:"actor"`
	Modality      Modality             `json:"modality"`
	Action        string               `json:"action"`
	Conditions    []Condition          `json:"conditions"`
	Exceptions    []Condition          `json:"exceptions"`
	Temporal      []TemporalConstraint `json:"temporal"`
	Scope         string               `json:"scope"`
	Priority      string               `json:"priority"`
	Confidence    float64              `json:"confidence"`
}

// ExternalReference points from a document to a file that is not in the analyzed folder, such as a
// skill that the runtime copies in at deploy time. References to the same missing file share a Key.
type ExternalReference struct {
	ID               int64        `json:"id"`
	AnalysisID       int64        `json:"analysis_id"`
	SourceDocumentID int64        `json:"source_document_id"`
	Key              string       `json:"key"`
	Name             string       `json:"name"`
	Kind             DocumentKind `json:"kind"`
	// Path is the reference as written, e.g. "$WORKSPACE/phase-skills/vpn-connect/SKILL.md".
	Path string `json:"path"`
	Line int    `json:"line"`
}

// ParsedDocument is the ingestion output for one file before it is persisted.
type ParsedDocument struct {
	Document Document
	Sections []ParsedSection
	Links    []ParsedLink
	External []ParsedExternalReference
}

// ParsedExternalReference is an ExternalReference before it is persisted.
type ParsedExternalReference struct {
	Key  string
	Name string
	Kind DocumentKind
	Path string
	Line int
}

// ParsedSection references its parent by index into ParsedDocument.Sections (-1 for none).
type ParsedSection struct {
	Section     Section
	ParentIndex int
}

// ParsedLink points to another document by its project-relative path.
type ParsedLink struct {
	TargetPath string
	Kind       LinkKind
	Line       int
}

// Structure is a persisted analysis snapshot of documents, sections and links.
type Structure struct {
	Documents []Document
	Sections  []Section
	Links     []DocumentLink
	External  []ExternalReference
}
