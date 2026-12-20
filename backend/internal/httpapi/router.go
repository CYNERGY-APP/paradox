// Package httpapi exposes the services over a JSON REST API. Handlers stay thin:
// they parse input, call a service and encode the result.
package httpapi

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/CYNERGY-APP/paradox/backend/internal/service"
)

func NewRouter(projects *service.ProjectService, analyses *service.AnalysisService, folders *service.FolderService,
	logger *slog.Logger) http.Handler {
	h := &handlers{projects: projects, analyses: analyses, folders: folders, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", h.health)
	mux.HandleFunc("GET /api/folders", h.listFolders)
	mux.HandleFunc("POST /api/git/test", h.testRemote)
	mux.HandleFunc("GET /api/projects", h.listProjects)
	mux.HandleFunc("POST /api/projects", h.createProject)
	mux.HandleFunc("POST /api/projects/from-git", h.createGitProject)
	mux.HandleFunc("POST /api/projects/{projectID}/repository/test", h.testProjectRemote)
	mux.HandleFunc("POST /api/projects/{projectID}/repository/redownload", h.redownloadProject)
	mux.HandleFunc("GET /api/projects/{projectID}", h.getProject)
	mux.HandleFunc("PATCH /api/projects/{projectID}", h.renameProject)
	mux.HandleFunc("DELETE /api/projects/{projectID}", h.deleteProject)
	mux.HandleFunc("GET /api/projects/{projectID}/analyses", h.listAnalyses)
	mux.HandleFunc("POST /api/projects/{projectID}/analyses", h.startAnalysis)
	mux.HandleFunc("GET /api/analyses/{analysisID}", h.getAnalysis)
	mux.HandleFunc("DELETE /api/analyses/{analysisID}", h.deleteAnalysis)
	mux.HandleFunc("POST /api/analyses/{analysisID}/cancel", h.cancelAnalysis)
	mux.HandleFunc("POST /api/analyses/{analysisID}/retry", h.retryAnalysis)
	mux.HandleFunc("GET /api/analyses/{analysisID}/graph", h.analysisGraph)
	mux.HandleFunc("GET /api/analyses/{analysisID}/directives", h.analysisDirectives)
	mux.HandleFunc("GET /api/analyses/{analysisID}/conflicts", h.analysisConflicts)
	mux.HandleFunc("GET /api/documents/{documentID}", h.getDocument)
	return recoverPanics(logRequests(mux, logger), logger)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func logRequests(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		logger.Debug("request", "method", r.Method, "path", r.URL.Path, "status", recorder.status,
			"duration_ms", time.Since(started).Milliseconds())
	})
}

func recoverPanics(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("handler panicked", "panic", recovered, "path", r.URL.Path, "stack", string(debug.Stack()))
				writeJSON(w, logger, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
