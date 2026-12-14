package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/CYNERGY-APP/paradox/backend/internal/graph"
	"github.com/CYNERGY-APP/paradox/backend/internal/service"
)

type handlers struct {
	projects *service.ProjectService
	analyses *service.AnalysisService
	logger   *slog.Logger
}

type createProjectRequest struct {
	Name     string `json:"name"`
	RootPath string `json:"root_path"`
}

type renameProjectRequest struct {
	Name string `json:"name"`
}

func (h *handlers) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, h.logger, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *handlers) listProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := h.projects.List(r.Context())
	h.respond(w, http.StatusOK, projects, err)
}

func (h *handlers) createProject(w http.ResponseWriter, r *http.Request) {
	var request createProjectRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, h.logger, err)
		return
	}
	project, err := h.projects.Create(r.Context(), request.Name, request.RootPath)
	h.respond(w, http.StatusCreated, project, err)
}

func (h *handlers) getProject(w http.ResponseWriter, r *http.Request) {
	h.withID(w, r, "projectID", func(id int64) (any, error) { return h.projects.Get(r.Context(), id) })
}

func (h *handlers) renameProject(w http.ResponseWriter, r *http.Request) {
	var request renameProjectRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, h.logger, err)
		return
	}
	h.withID(w, r, "projectID", func(id int64) (any, error) { return h.projects.Rename(r.Context(), id, request.Name) })
}

func (h *handlers) deleteProject(w http.ResponseWriter, r *http.Request) {
	h.withDelete(w, r, "projectID", h.projects.Delete)
}

func (h *handlers) deleteAnalysis(w http.ResponseWriter, r *http.Request) {
	h.withDelete(w, r, "analysisID", h.analyses.Delete)
}

func (h *handlers) cancelAnalysis(w http.ResponseWriter, r *http.Request) {
	h.withDelete(w, r, "analysisID", h.analyses.Cancel)
}

func (h *handlers) listAnalyses(w http.ResponseWriter, r *http.Request) {
	h.withID(w, r, "projectID", func(id int64) (any, error) { return h.analyses.List(r.Context(), id) })
}

func (h *handlers) startAnalysis(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "projectID")
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	analysis, err := h.analyses.Start(r.Context(), id)
	h.respond(w, http.StatusAccepted, analysis, err)
}

func (h *handlers) getAnalysis(w http.ResponseWriter, r *http.Request) {
	h.withID(w, r, "analysisID", func(id int64) (any, error) { return h.analyses.Get(r.Context(), id) })
}

func (h *handlers) analysisGraph(w http.ResponseWriter, r *http.Request) {
	view, err := graph.ParseView(r.URL.Query().Get("view"))
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	h.withID(w, r, "analysisID", func(id int64) (any, error) { return h.analyses.Graph(r.Context(), id, view) })
}

func (h *handlers) analysisDirectives(w http.ResponseWriter, r *http.Request) {
	h.withID(w, r, "analysisID", func(id int64) (any, error) { return h.analyses.Directives(r.Context(), id) })
}

func (h *handlers) analysisConflicts(w http.ResponseWriter, r *http.Request) {
	h.withID(w, r, "analysisID", func(id int64) (any, error) { return h.analyses.Conflicts(r.Context(), id) })
}

func (h *handlers) getDocument(w http.ResponseWriter, r *http.Request) {
	h.withID(w, r, "documentID", func(id int64) (any, error) { return h.analyses.Document(r.Context(), id) })
}

// withID parses a path ID, runs load and writes its result as 200 OK.
func (h *handlers) withID(w http.ResponseWriter, r *http.Request, name string, load func(int64) (any, error)) {
	id, err := pathID(r, name)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	result, err := load(id)
	h.respond(w, http.StatusOK, result, err)
}

// withDelete parses a path ID, runs remove and answers 204 No Content on success.
func (h *handlers) withDelete(w http.ResponseWriter, r *http.Request, name string, remove func(context.Context, int64) error) {
	id, err := pathID(r, name)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	if err := remove(r.Context(), id); err != nil {
		writeError(w, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) respond(w http.ResponseWriter, status int, payload any, err error) {
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, h.logger, status, payload)
}
