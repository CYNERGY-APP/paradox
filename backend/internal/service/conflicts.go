package service

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/CYNERGY-APP/paradox/backend/internal/conflict"
	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

type checkResult struct {
	job      conflict.Job
	findings []conflict.Finding
	err      error
}

// detectConflicts runs the detector over the extracted directives. Checks run concurrently;
// results are stored and counted here, one at a time, so progress writes never race.
func (s *AnalysisService) detectConflicts(ctx context.Context, analysis *domain.Analysis, structure domain.Structure,
	logger *slog.Logger) error {
	directives, err := s.store.ListDirectives(ctx, analysis.ID)
	if err != nil {
		return err
	}
	jobs := s.detector.Plan(conflict.Input{Directives: directives, HeadingPaths: headingPaths(structure)})
	analysis.ConflictChecksTotal = len(jobs)
	if err := s.store.UpdateAnalysis(ctx, *analysis); err != nil {
		return err
	}
	logger.Info("conflict detection started", "detector", s.detector.Name(), "checks", len(jobs))

	checkCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var fatal, firstFailure error
	// Results are drained to the end even after a fatal error, so no worker blocks on send.
	for result := range s.runChecks(checkCtx, jobs) {
		if fatal != nil {
			continue
		}
		if err := s.recordCheck(ctx, analysis, result, logger); err != nil {
			if ctx.Err() != nil {
				err = fmt.Errorf("analysis interrupted: %w", ctx.Err())
			}
			fatal = err
			cancel()
			continue
		}
		if result.err != nil {
			firstFailure = cmp.Or(firstFailure, result.err)
		}
	}
	if fatal != nil {
		return fatal
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("analysis interrupted: %w", err)
	}
	if analysis.ConflictChecksTotal > 0 && analysis.ConflictChecksFailed == analysis.ConflictChecksTotal {
		return fmt.Errorf("conflict detection failed for every check, first error: %w", firstFailure)
	}
	return nil
}

// recordCheck stores one check's conflicts and updates progress. A failed check is counted and
// logged; only storage errors and cancellation are returned.
func (s *AnalysisService) recordCheck(ctx context.Context, analysis *domain.Analysis, result checkResult, logger *slog.Logger) error {
	if result.err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		analysis.ConflictChecksFailed++
		logger.Warn("conflict check failed", "check", result.job.Label, "error", result.err)
	} else {
		conflicts := conflict.Normalize(result.job, result.findings)
		for i := range conflicts {
			conflicts[i].AnalysisID = analysis.ID
			conflicts[i].Detector = s.detector.Name()
		}
		inserted, err := s.store.InsertConflicts(ctx, conflicts)
		if err != nil {
			return err
		}
		analysis.ConflictsTotal += inserted
	}
	analysis.ConflictChecksDone++
	return s.store.UpdateAnalysis(ctx, *analysis)
}

// runChecks runs jobs on a bounded worker pool. The channel closes once every started job
// has reported; jobs not yet started when ctx ends are skipped.
func (s *AnalysisService) runChecks(ctx context.Context, jobs []conflict.Job) <-chan checkResult {
	queue := make(chan conflict.Job)
	results := make(chan checkResult)
	var workers sync.WaitGroup
	for range min(s.checkWorkers, max(len(jobs), 1)) {
		workers.Go(func() {
			for job := range queue {
				results <- s.check(ctx, job)
			}
		})
	}
	go func() {
		defer close(queue)
		for _, job := range jobs {
			select {
			case queue <- job:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		workers.Wait()
		close(results)
	}()
	return results
}

// check runs one job and turns a panic into an error, since it runs outside the analysis goroutine.
func (s *AnalysisService) check(ctx context.Context, job conflict.Job) (result checkResult) {
	result.job = job
	defer func() {
		if recovered := recover(); recovered != nil {
			s.logger.Error("conflict check panicked", "check", job.Label, "panic", recovered, "stack", string(debug.Stack()))
			result.err = fmt.Errorf("internal error in %s: %v", job.Label, recovered)
		}
	}()
	result.findings, result.err = s.detector.Check(ctx, job)
	return result
}

func headingPaths(structure domain.Structure) map[int64]string {
	sections := make(map[int64]domain.Section, len(structure.Sections))
	for _, section := range structure.Sections {
		sections[section.ID] = section
	}
	paths := make(map[int64]string, len(structure.Sections))
	for _, section := range structure.Sections {
		paths[section.ID] = strings.Join(headingPath(section, sections), " > ")
	}
	return paths
}
