package api

// handlers_jobs.go is the HTTP surface of the unified async job runner
// (ADR-0005, RE_ARCHITECTURE_BLUEPRINT.md §8): create / inspect / cancel a job
// and a single SSE stream of job state changes. It is a thin adapter over
// internal/platform/jobs — decode, delegate, map errors, encode — holding no
// business logic. Job kinds are registered on the runner separately; until the
// real long-ops are migrated into kinds, an unknown kind is a 400.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/events"
	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
)

const (
	// jobsPath is the job collection; a job is jobsPath + "/" + its id.
	jobsPath = APIVersionPrefix + "/jobs"

	// sseFrameBuffer bounds a stream connection's pending frame backlog. A
	// consumer that falls this far behind drops frames (it can re-sync with a
	// GET); the streams favour liveness over guaranteed delivery, like the card
	// hub.
	sseFrameBuffer = 64

	// jobIdempotencyCapacity bounds the in-memory Idempotency-Key cache. The
	// oldest key is evicted past this; idempotency is best-effort within that
	// window, which covers the realistic client-retry case.
	jobIdempotencyCapacity = 256

	// jobsRetention is how long terminal jobs are kept for inspection before a
	// retention sweep may remove them.
	jobsRetention = time.Hour

	// jobsShutdownTimeout bounds the graceful drain of the runner and event bus
	// on Server.Shutdown (see drainJobSubstrate).
	jobsShutdownTimeout = 5 * time.Second
)

// jobKindFeature names the licence feature a paid job kind is sold under.
// POST /jobs is one route for every kind, so the route gate cannot tell them
// apart and the handler answers the 422 itself, as the reports handler does for
// a PDF.
func jobKindFeature(kind string) (string, bool) {
	switch kind {
	case qosSendJobKind, qosListenJobKind, qosSingleHostJobKind:
		return dscpVerificationFeature, true
	case vulnScanJobKind:
		return vulnScanFeature, true
	case pathMonitorJobKind, multiPathJobKind, pathMTUJobKind:
		return pathAnalysisFeature, true
	}
	return "", false
}

// CreateJobRequest is the POST /jobs body: a job kind plus opaque,
// kind-specific parameters passed through verbatim to the kind's handler.
type CreateJobRequest struct {
	Kind   string          `json:"kind"`
	Params json.RawMessage `json:"params,omitempty"`
}

// JobResponse is the transport view of a [jobs.Job].
type JobResponse struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	State    string  `json:"state"`
	Progress float64 `json:"progress"`
	Result   any     `json:"result,omitempty"`
	// Detail is a running job's structured progress, in its kind's shape
	// (SpeedtestProgressResponse, IperfProgressResponse, multicast.ListenProgress);
	// absent when the kind
	// reports none or the job has ended.
	Detail any `json:"detail,omitempty"`
	// Err, ErrCode and ErrHint describe a failed job in the fleet error
	// shape: what happened, its closed-set code and the next step.
	Err     string `json:"error,omitempty"`
	ErrCode string `json:"errorCode,omitempty"`
	ErrHint string `json:"errorHint,omitempty"`
}

// toJobResponse maps a domain job snapshot to its transport view.
func toJobResponse(j jobs.Job) JobResponse {
	return JobResponse{
		ID:       j.ID,
		Kind:     j.Kind,
		State:    string(j.State),
		Progress: j.Progress,
		Result:   j.Result,
		Detail:   j.Detail,
		Err:      j.Err,
		ErrCode:  j.ErrCode,
		ErrHint:  j.ErrHint,
	}
}

// LatestJobResponse is the newest succeeded job of a kind; Job is null when the
// kind has never finished one.
type LatestJobResponse struct {
	Job *JobResponse `json:"job"`
}

// latestJobKinds are the kinds whose last result any signed-in user may read:
// the Performance card shows it to a viewer, who cannot run the test. A job's
// own route stays operator-only, so a kind is listed here deliberately.
func latestJobKind(kind string) bool {
	return kind == speedtestJobKind || kind == iperfJobKind
}

// handleLatestJob serves GET /api/v1/jobs/latest?kind=: the most recent
// succeeded job of a listed kind the caller may see.
func (s *Server) handleLatestJob(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if !latestJobKind(kind) {
		writeErr(w, r, apierr.Invalid("kind",
			"The last result is kept for the speedtest and iperf jobs only.",
			"Ask for kind=speedtest or kind=iperf."))
		return
	}
	resp := LatestJobResponse{}
	if j, ok := s.jobsRunner().LatestSucceeded(kind, jobCallerClient(r)); ok {
		job := toJobResponse(j)
		resp.Job = &job
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, resp)
}

// routedKindRefusal refuses a kind that has its own route. A configuration
// backup, a push plan or a Windows inventory run belongs to the caller's
// client, which this tenant-blind route cannot carry.
func routedKindRefusal(kind string) *apierr.Error {
	var what, next string
	switch kind {
	case deviceConfigJobKind:
		what, next = "Configuration backups do not start", "Start one with POST `"+deviceConfigRunPath+"`."
	case deviceConfigPushPlanJobKind:
		what, next = "Configuration pushes are not planned", "Plan one with POST `"+deviceConfigPushesPath+"`."
	case deviceConfigPushApplyJobKind:
		what, next = "Configuration pushes are not applied",
			"Apply one with POST `"+deviceConfigPushesPath+"/{planId}/apply`."
	case wmiJobKind:
		what, next = "Windows inventory runs do not start", "Start one with POST `"+wmiRunsPath+"`."
	default:
		return nil
	}
	return apierr.Invalid("kind", what+" through the jobs endpoint.", next)
}

// handleJobs is the /jobs collection handler: POST creates a job. The mutating
// method is operator-gated by writeGated at registration.
func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, r)
		return
	}

	var req CreateJobRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeJSON) {
		return
	}
	if req.Kind == "" {
		writeErr(
			w,
			r,
			apierr.Invalid(
				"kind",
				"The job needs a kind.",
				"Update the client: it must name the kind of job to start.",
			),
		)
		return
	}
	if refusal := routedKindRefusal(req.Kind); refusal != nil {
		writeErr(w, r, refusal)
		return
	}
	if feature, ok := jobKindFeature(req.Kind); ok && !s.hasFeature(feature) {
		s.sendFeatureGate(w, r, feature)
		return
	}
	if refusal := s.jobInterfaceRefusal(r, req); refusal != nil {
		writeErr(w, r, refusal)
		return
	}

	// Idempotency: a repeated Idempotency-Key replays the original job rather
	// than creating a duplicate; the same key with a different body conflicts.
	key := r.Header.Get("Idempotency-Key")
	if key != "" {
		switch res := s.jobIdempotency().check(r.Context(), key, req); res.kind {
		case idemConflict:
			writeErr(
				w,
				r,
				apierr.New(
					apierr.Conflict,
					"That Idempotency-Key was already used for a job with different parameters.",
					"Send a new Idempotency-Key for a different job, or resend the original parameters to get the original job.",
				),
			)
			return
		case idemHit:
			if j, ok := s.jobsRunner().Get(res.id); ok {
				apierr.WriteJSON(w, r, logger, http.StatusOK, toJobResponse(j))
				return
			}
			// Original job was retained-out; fall through and create afresh.
		case idemMiss:
		}
	}

	id, err := s.jobsRunner().Submit(req.Kind, req.Params)
	if err != nil {
		writeJobError(w, r, err)
		return
	}
	if key != "" {
		s.jobIdempotency().store(r.Context(), key, req, id)
	}

	j, _ := s.jobsRunner().Get(id)
	w.Header().Set("Location", jobsPath+"/"+id)
	apierr.WriteJSON(w, r, logger, http.StatusCreated, toJobResponse(j))
}

// jobVisibleTo reports whether a job is the caller's to see or cancel: a job
// no client owns is everyone's, an owned one only its client's. A caller with
// no client claim (callerClient "") sees only unowned jobs.
func jobVisibleTo(j jobs.Job, callerClient string) bool {
	return j.ClientID == "" || j.ClientID == callerClient
}

// jobCallerClient is the client on the request's claim, or "" for none.
func jobCallerClient(r *http.Request) string {
	clientID, err := auth.ClientIDFromContext(r.Context())
	if err != nil {
		return ""
	}
	return clientID
}

// handleJobByID is the /jobs/{jobId} item handler: GET inspects, DELETE
// cancels. DELETE is operator-gated by writeGated; GET is a safe read. Another
// client's job is answered as one that does not exist.
func (s *Server) handleJobByID(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	id := r.PathValue("jobId")

	if r.Method != http.MethodGet && r.Method != http.MethodDelete {
		writeMethodNotAllowed(w, r)
		return
	}
	j, ok := s.jobsRunner().Get(id)
	if !ok || !jobVisibleTo(j, jobCallerClient(r)) {
		writeErr(w, r, errJobNotFound())
		return
	}
	if r.Method == http.MethodGet {
		apierr.WriteJSON(w, r, logger, http.StatusOK, toJobResponse(j))
		return
	}
	if err := s.jobsRunner().Cancel(id); err != nil {
		writeJobError(w, r, err)
		return
	}
	// Cancellation is asynchronous; return the current snapshot with 202.
	j, _ = s.jobsRunner().Get(id)
	apierr.WriteJSON(w, r, logger, http.StatusAccepted, toJobResponse(j))
}

// handleJobsEvents streams every job state change the caller may see (see
// jobVisibleTo) as SSE, bridged from the events bus. One stream covers all
// jobs (clients filter by id), replacing the per-operation status-poll
// endpoints.
func (s *Server) handleJobsEvents(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, r)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(
			w,
			r,
			localErr(r, apierr.Precondition, "errors.sse.streamingUnsupported", "errors.sse.streamingUnsupportedHint"),
		)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // disable nginx buffering

	// Per-connection backlog. The bus delivers on its own goroutine; the push
	// handler must never block it, so a full buffer drops (re-syncable via GET).
	ch := make(chan []byte, sseFrameBuffer)
	unsubscribe := s.subscribeJobEvents(ch, jobCallerClient(r))
	defer unsubscribe()

	// Signal the stream is live: subscriptions are now active, so no state
	// change from this point is missed.
	if _, err := w.Write([]byte(": ready\n\n")); err != nil {
		return
	}
	flusher.Flush()

	pumpSSE(r.Context(), w, flusher, ch, logger)
}

// subscribeJobEvents fans every state change of a job callerClient may see
// into ch and returns a single unsubscribe func. The push never blocks the
// bus: a full backlog is dropped (the client re-syncs with GET /jobs/{id}).
// One subscription takes every state: a client keeps the last frame it got, so
// an older state must never follow a newer one.
func (s *Server) subscribeJobEvents(ch chan<- []byte, callerClient string) func() {
	push := func(_ context.Context, ev events.Event) {
		je, isJob := ev.(jobs.JobEvent)
		if !isJob || !jobVisibleTo(je.Job, callerClient) {
			return
		}
		data, err := json.Marshal(toJobResponse(je.Job))
		if err != nil {
			return
		}
		select {
		case ch <- sseFrame("job", data):
		default: // consumer too slow; drop this event
		}
	}

	states := jobs.States()
	topics := make([]string, 0, len(states))
	for _, st := range states {
		topics = append(topics, jobs.Topic(st))
	}
	return s.eventBus().SubscribeAll(topics, push)
}

// pumpSSE writes queued frames and periodic heartbeats until the client
// disconnects (ctx cancelled) or a write fails. It is the stream's only writer:
// producers hand it whole frames, so frames never interleave and nothing is
// written once the handler returns.
func pumpSSE(
	ctx context.Context,
	w http.ResponseWriter,
	flusher http.Flusher,
	ch <-chan []byte,
	logger *slog.Logger,
) {
	heartbeat := time.NewTicker(sseHeartbeatInterval)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case frame := <-ch:
			if _, err := w.Write(frame); err != nil {
				logger.DebugContext(ctx, "SSE write error", "error", err)
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := w.Write([]byte(": heartbeat\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// sseFrame builds one named SSE frame around already-marshalled JSON. It is
// assembled as bytes (not a value-interpolating Fprintf) so the data is
// emitted verbatim and the output-escaping gate stays satisfied.
func sseFrame(event string, data []byte) []byte {
	var b bytes.Buffer
	b.WriteString("event: " + event + "\ndata: ")
	b.Write(data)
	b.WriteString("\n\n")
	return b.Bytes()
}

// submitClientJob starts a job owned by the caller's client and answers 201
// with it, Location naming it. audit writes the action's audit line once the
// job id is known.
func (s *Server) submitClientJob(
	w http.ResponseWriter, r *http.Request, clientID, kind string, params any, audit func(jobID string),
) {
	logger := logging.FromContext(r.Context())
	id, err := s.jobsRunner().SubmitFor(clientID, kind, params)
	if err != nil {
		writeJobError(w, r, err)
		return
	}
	audit(id)
	j, _ := s.jobsRunner().Get(id)
	w.Header().Set("Location", jobsPath+"/"+id)
	apierr.WriteJSON(w, r, logger, http.StatusCreated, toJobResponse(j))
}

// writeJobError maps a runner sentinel error to its response.
func writeJobError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, jobs.ErrUnknownKind):
		writeErr(w, r, apierr.Wrap(
			err,
			apierr.InvalidInput,
			"Seed does not know that kind of job.",
			"Update the client: it asked for a job kind this version does not run.",
		).
			WithField("kind"))
	case errors.Is(err, jobs.ErrAtCapacity):
		writeErr(w, r, apierr.Wrap(err, apierr.Unavailable,
			"Seed is already running as many jobs as it allows at once.",
			"Wait for a running scan or test to finish, then start this one again.").WithRetryAfter(jobRetryAfter))
	case errors.Is(err, update.ErrRunLockHeld):
		writeErr(w, r, apierr.Wrap(err, apierr.Conflict,
			"Seed is installing an update, so it is not starting runs.",
			"Start it again once the update has finished and Seed is back."))
	case errors.Is(err, jobs.ErrNotFound):
		writeErr(w, r, errJobNotFound().WithCause(err))
	case errors.Is(err, jobs.ErrClosed):
		writeErr(w, r, apierr.Wrap(err, apierr.Unavailable,
			"The job runner is shutting down with the service.",
			"Wait for the service to restart, then retry."))
	default:
		writeErr(w, r, apierr.Wrap(err, apierr.Internal,
			"The job could not be submitted.",
			"Retry once. If it fails again, report it with the request ID shown here."))
	}
}

// errJobNotFound is a job ID the runner does not hold.
func errJobNotFound() *apierr.Error {
	return apierr.New(apierr.NotFound, "That job does not exist; finished jobs are kept only for a while.",
		"Start the action again to get a new job.")
}

// jobRetryAfter is the wait advised when the runner is at capacity: long
// enough for a typical scan step to free a slot.
const jobRetryAfter = 10 * time.Second

// jobsRoutes returns the unified job-runner routes (ADR-0005). POST (create)
// and DELETE (cancel) are mutating -> operator-gated via writeGated; GET
// (status) and the SSE stream are safe reads. The literal /jobs/events pattern
// out-ranks /jobs/{jobId} in net/http's ServeMux (the more specific wins).
func (s *Server) jobsRoutes() []route.Route {
	op := roles.Operator
	return []route.Route{
		{
			Path:    APIVersionPrefix + "/jobs",
			Handler: s.handleJobs,
			Methods: []string{http.MethodPost},
			Scope:   op,
			Limiter: limitEndpoint,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/jobs/events",
			Handler: s.handleJobsEvents,
			Methods: []string{http.MethodGet},
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/jobs/latest",
			Handler: s.handleLatestJob,
			Methods: []string{http.MethodGet},
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/jobs/{jobId}",
			Handler: s.handleJobByID,
			Methods: []string{http.MethodGet, http.MethodDelete},
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
	}
}

// --- idempotency cache ----------------------------------------------------

// idemKind is the outcome of an idempotency-key lookup.
type idemKind int

const (
	idemMiss     idemKind = iota // unseen key — caller should create
	idemHit                      // same key + same request — replay the job
	idemConflict                 // same key, different request — reject
)

// idemResult is a lookup outcome plus the prior job id when it is a hit.
type idemResult struct {
	id   string
	kind idemKind
}

// idemEntry binds an Idempotency-Key to the job it created and a hash of the
// request, so reuse with a different body can be detected as a conflict.
type idemEntry struct {
	jobID string
	hash  string
}

// jobIdempotencyCache is a bounded, in-memory Idempotency-Key store. It is
// best-effort: keys evict in FIFO order past the capacity, and two genuinely
// simultaneous identical submits may both create (the realistic case is a
// sequential client retry, which is deduplicated). Durable idempotency arrives
// with persistence in Phase 5.
type jobIdempotencyCache struct {
	mu    sync.Mutex
	byKey map[string]idemEntry
	order []string
	cap   int
}

func newJobIdempotencyCache(capacity int) *jobIdempotencyCache {
	return &jobIdempotencyCache{byKey: make(map[string]idemEntry), cap: capacity}
}

// requestHash fingerprints the kind + params so a reused key with a changed
// body is detectable.
func requestHash(req CreateJobRequest) string {
	h := sha256.New()
	h.Write([]byte(req.Kind))
	h.Write([]byte{0})
	h.Write(req.Params)
	return hex.EncodeToString(h.Sum(nil))
}

// jobIdempotencyStore dedups POST /jobs by Idempotency-Key. The in-memory
// jobIdempotencyCache (no database) and the durable dbJobIdempotency both
// satisfy it; ctx is honored by the durable implementation and ignored by the
// cache. Both are best-effort: a backend error degrades to idemMiss (create)
// rather than failing the request.
type jobIdempotencyStore interface {
	check(ctx context.Context, key string, req CreateJobRequest) idemResult
	store(ctx context.Context, key string, req CreateJobRequest, jobID string)
}

// check classifies a key against a request without recording anything.
func (c *jobIdempotencyCache) check(
	_ context.Context,
	key string,
	req CreateJobRequest,
) idemResult {
	h := requestHash(req)
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.byKey[key]
	if !ok {
		return idemResult{kind: idemMiss}
	}
	if e.hash != h {
		return idemResult{kind: idemConflict}
	}
	return idemResult{id: e.jobID, kind: idemHit}
}

// store records the job a key created, evicting the oldest key past capacity.
func (c *jobIdempotencyCache) store(
	_ context.Context,
	key string,
	req CreateJobRequest,
	jobID string,
) {
	h := requestHash(req)
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.byKey[key]; !exists {
		c.order = append(c.order, key)
		if len(c.order) > c.cap {
			oldest := c.order[0]
			c.order = c.order[1:]
			delete(c.byKey, oldest)
		}
	}
	c.byKey[key] = idemEntry{jobID: jobID, hash: h}
}
