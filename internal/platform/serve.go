// SPDX-License-Identifier: AGPL-3.0-only

package platform

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/platform/tlsserve"
)

// DefaultShutdownTimeout is how long Serve waits for in-flight requests and jobs after ctx
// ends. With DefaultJobStopTimeout it fits in the 30-second grace period that Kubernetes and ECS
// give after SIGTERM.
const DefaultShutdownTimeout = 25 * time.Second

// DefaultJobStopTimeout is how long Serve waits, after ShutdownTimeout canceled the job in
// progress, for the job runner to return before Serve abandons it.
const DefaultJobStopTimeout = 3 * time.Second

// httpWriteTimeout is the WriteTimeout of the HTTP server: a handler that takes longer gets no
// answer through. Handlers that wait on remote services stay below it (translation.RequestTimeout).
const httpWriteTimeout = 60 * time.Second

// ServeOptions configure Serve.
type ServeOptions struct {
	// Listener, when set, is used instead of listening on the configured address.
	Listener net.Listener
	// MetricsListener, when set, is used instead of listening on metrics_listen.
	MetricsListener net.Listener
	// PprofListener, when set, is used instead of listening on pprof_listen.
	PprofListener net.Listener
	// HTTPListener, when set, is used instead of listening on tls_http_listen, the plain HTTP
	// port that redirects to https with tls other than off.
	HTTPListener net.Listener
	// ShutdownTimeout bounds the graceful shutdown; the default is DefaultShutdownTimeout.
	ShutdownTimeout time.Duration
	// JobStopTimeout bounds the wait for the job runner after ShutdownTimeout canceled its
	// job; the default is DefaultJobStopTimeout.
	JobStopTimeout time.Duration
	// TLSFileCheckInterval is how often the files of tls = files are looked at; the default is
	// tlsserve.FileCheckInterval. Tests only.
	TLSFileCheckInterval time.Duration
	// DomainsRetry is how often a process that could not verify its domains at the start tries
	// again; the default is defaultDomainsRetry. Tests only.
	DomainsRetry time.Duration
}

// Serve runs the App in its configured role until ctx ends, then shuts down gracefully:
//
//   - every role serves HTTP on the listen address (the worker role only the health checks); with
//     tls other than off, the web and all roles serve HTTPS there instead, and plain HTTP on
//     tls_http_listen that redirects to https;
//   - with metrics_exporter = prometheus, every role serves GET /metrics on metrics_listen;
//   - with pprof_listen set, every role serves the Go runtime's profiles there;
//   - the worker and all roles run the job runner and the scheduler of periodic jobs, or with
//     queue = cloudtasks or sqs serve the endpoints that run the jobs and tick the periodic ones;
//   - with voice = sfu, the all and sfu roles run the media node (VoiceNode): it starts before the
//     listener serves its WebSocket, and on shutdown it moves its rooms to other nodes and waits
//     for its clients to leave before the requests are awaited;
//   - every role first ensures the built-in roles, giving admin every permission.
//
// A process that started before the schema was applied or while the database was down verifies
// host and account_domain as soon as it can, and stops with an error when they differ. Until then
// it answers only the health checks (503 to every other request) and runs no jobs.
//
// When ctx ends or a goroutine of kernel.Go panics, Serve stops accepting connections and claiming jobs, and waits up to
// ShutdownTimeout for the requests and the job in progress to finish. After the timeout it
// cancels their contexts, closes the remaining connections, and waits up to JobStopTimeout for
// the job runner to return; a job that ignores the cancellation is abandoned, and the queue
// runs it again once its lease expires (at-least-once delivery). The open streams end when the shutdown starts; the broker of the streams closes then
// in the web and all roles, and after the jobs in the worker role. Serve returns nil after a graceful shutdown and an error when it cannot listen,
// the server fails, a goroutine panicked, or the timeout was hit.
func Serve(ctx context.Context, a *App, opts ServeOptions) error {
	if opts.ShutdownTimeout <= 0 {
		opts.ShutdownTimeout = DefaultShutdownTimeout
	}
	if opts.JobStopTimeout <= 0 {
		opts.JobStopTimeout = DefaultJobStopTimeout
	}
	ln := opts.Listener
	if ln == nil {
		var err error
		if ln, err = (&net.ListenConfig{}).Listen(ctx, "tcp", a.Config.Listen); err != nil {
			return fmt.Errorf("listen: %w", err)
		}
	}

	// Requests and jobs run under hardCtx, which outlives ctx by the shutdown timeout.
	hardCtx, hardStop := context.WithCancel(context.WithoutCancel(ctx))
	defer hardStop()

	tlsLn, err := a.startTLS(ctx, opts.HTTPListener)
	if err != nil {
		_ = ln.Close()
		return err
	}
	if a.VoiceNode != nil {
		// The media node of voice = sfu (ADR-0101 §10): its sockets open before the WebSocket
		// that leads to them serves.
		if err := a.VoiceNode.Start(ctx); err != nil {
			_ = ln.Close()
			tlsLn.close()
			return fmt.Errorf("voice media node: %w", err)
		}
	}

	srv := &http.Server{
		Handler:           a.warnPlainWithoutProxy(a.handler(true)),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      httpWriteTimeout,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(a.Logger.Handler(), slog.LevelWarn),
		BaseContext:       func(net.Listener) context.Context { return hardCtx },
	}
	if tlsLn != nil {
		a.configureTLS(srv)
	}
	// Open streams never finish on their own: end them when the shutdown starts, so that it
	// waits only for the other requests. A worker has no streams and keeps sending the signals
	// of its jobs to the other processes until the jobs stop.
	if a.Config.Role.ServesAPI() {
		srv.RegisterOnShutdown(func() {
			closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), opts.ShutdownTimeout)
			defer cancel()
			a.shutDownStreams(closeCtx)
		})
	}
	metricsSrv, err := a.serveMetrics(ctx, opts.MetricsListener)
	if err != nil {
		_ = ln.Close()
		tlsLn.close()
		return err
	}
	pprofSrv, err := a.servePprof(ctx, opts.PprofListener)
	if err != nil {
		_ = ln.Close()
		tlsLn.close()
		if metricsSrv != nil {
			_ = metricsSrv.ln.Close()
		}
		return err
	}
	serveErr := make(chan error, 4)
	// The panic of a goroutine of kernel.Go stops the server as a failure (ADR-0103 §5).
	fatal := make(chan error, 1)
	defer a.ErrorReporter.setStop(func(cause error) {
		select {
		case fatal <- cause:
		default: // a shutdown has already been asked for
		}
	})()
	// Nothing that writes or runs jobs under the configured domains starts before they are
	// verified: this closes when they are, and until then the listener answers only the health
	// checks (Handler's gate) and the job runner and the scheduler wait.
	verified := make(chan struct{})
	if a.domainsVerified.Load() {
		a.afterDomainsVerified(ctx)
		close(verified)
	} else {
		a.Logger.WarnContext(ctx, "host and account_domain not verified yet; the process serves only health checks and runs no jobs until they are")
		retry := opts.DomainsRetry
		if retry <= 0 {
			retry = defaultDomainsRetry
		}
		kernel.Go(ctx, "serve.verify_domains", a.ErrorReporter, func(ctx context.Context) {
			if err := a.awaitDomains(ctx, retry); err != nil {
				select {
				case fatal <- err:
				default: // a shutdown has already been asked for
				}
				return
			}
			if a.domainsVerified.Load() { // otherwise ctx ended first
				a.afterDomainsVerified(ctx)
				close(verified)
			}
		})
	}
	served := make(chan struct{}) // closed when srv takes no more connections
	if tlsLn != nil {
		kernel.Go(ctx, "http.serve", a.ErrorReporter, func(context.Context) {
			defer close(served)
			serveErr <- srv.ServeTLS(ln, "", "")
		})
		tlsLn.run(ctx, a, cmp.Or(opts.TLSFileCheckInterval, tlsserve.FileCheckInterval), serveErr)
		a.startACME(ctx, verified)
	} else {
		kernel.Go(ctx, "http.serve", a.ErrorReporter, func(context.Context) {
			defer close(served)
			serveErr <- srv.Serve(ln)
		})
	}
	if metricsSrv != nil {
		kernel.Go(ctx, "http.serve_metrics", a.ErrorReporter, func(context.Context) {
			if err := metricsSrv.srv.Serve(metricsSrv.ln); !errors.Is(err, http.ErrServerClosed) {
				serveErr <- fmt.Errorf("metrics: %w", err)
			}
		})
	}
	if pprofSrv != nil {
		kernel.Go(ctx, "http.serve_pprof", a.ErrorReporter, func(context.Context) {
			if err := pprofSrv.srv.Serve(pprofSrv.ln); !errors.Is(err, http.ErrServerClosed) {
				serveErr <- fmt.Errorf("pprof: %w", err)
			}
		})
	}

	// The plugin of images declares the formats that only it decodes, which uploads take without calling it (ADR-0146 §13).
	if d, ok := a.MediaProcessor.(mediaDescriber); ok {
		kernel.Go(ctx, "media.plugin.describe", a.ErrorReporter, d.Run)
	}

	var jobs sync.WaitGroup
	stopJobs := make(chan struct{})
	// With a push receiver, the requests of the platform's queue run the jobs and those of its
	// scheduler tick the periodic ones (ADR-0004 §12). The line "started" names which (jobsRun).
	jobsRun := jobsRunNone
	switch {
	case !a.Config.Role.RunsJobs():
	case a.pushReceiver != nil:
		jobsRun = jobsRunPush
	default:
		jobsRun = jobsRunPull
	}
	if jobsRun == jobsRunPull {
		if len(a.skippedJobTypes) > 0 {
			a.Logger.InfoContext(ctx, "this worker skips these job types; another worker has to run them", slog.Any("job_types", a.skippedJobTypes))
		}
		goJob(hardCtx, &jobs, "queue.run", a.ErrorReporter, func(ctx context.Context) {
			if domainsSettled(verified, stopJobs) {
				a.Logger.InfoContext(ctx, "job runner started")
				_ = a.runJobs(ctx, stopJobs)
			}
		})
		if a.Scheduler != nil {
			goJob(hardCtx, &jobs, "queue.schedule", a.ErrorReporter, func(ctx context.Context) {
				if domainsSettled(verified, stopJobs) {
					a.Scheduler.RunUntil(ctx, stopJobs, 0)
				}
			})
		}
	}
	if a.wakeRouter != nil {
		// Every process that sends signals needs the same routes; the hash makes them comparable.
		routes, hash := a.Config.QueueRoutesSummary()
		a.Logger.InfoContext(ctx, "wake-up signals are routed by job type; every process needs the same routes",
			slog.String("routes", routes), slog.String("routes_hash", hash))
	}
	a.logOriginCheck(ctx)
	a.Logger.InfoContext(ctx, "started", slog.String("role", string(a.Config.Role)), slog.String("addr", ln.Addr().String()),
		slog.Bool("tls", tlsLn != nil), slog.String("jobs", jobsRun))

	select {
	case <-ctx.Done():
	case err = <-serveErr:
		err = fmt.Errorf("http server: %w", err)
	case err = <-fatal:
	}
	a.Logger.InfoContext(ctx, "shutting down", slog.Duration("timeout", opts.ShutdownTimeout))
	close(stopJobs)

	graceCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), opts.ShutdownTimeout)
	defer cancel()
	if a.VoiceNode != nil {
		// The node moves its rooms to other nodes while the listener still takes the clients that
		// come back to it (ADR-0101 §14), and leaves the rest of the timeout to the requests.
		drainCtx, stopDrain := context.WithTimeout(graceCtx, opts.ShutdownTimeout-min(opts.ShutdownTimeout/5, voiceDrainReserve))
		a.VoiceNode.Drain(drainCtx)
		stopDrain()
	}
	// Shutdown does not wait for a connection that Serve has accepted and not registered yet: let
	// Serve return first, so that no connection is dropped unanswered.
	_ = ln.Close()
	<-served
	if shutdownErr := srv.Shutdown(graceCtx); shutdownErr != nil {
		err = errors.Join(err, fmt.Errorf("http server shutdown: %w", shutdownErr))
	}
	tlsLn.shutdown(graceCtx)
	if metricsSrv != nil {
		// A scrape is short; the metrics stay available while the requests finish.
		_ = metricsSrv.srv.Shutdown(graceCtx)
	}
	if pprofSrv != nil {
		// The profiles stay available while the requests finish, to show what a shutdown waits
		// for; a profile still being taken is cut rather than awaited.
		_ = pprofSrv.srv.Close()
	}
	jobsDone := make(chan struct{})
	kernel.Go(graceCtx, "serve.wait_jobs", a.ErrorReporter, func(context.Context) { jobs.Wait(); close(jobsDone) })
	select {
	case <-jobsDone:
	case <-graceCtx.Done():
		err = errors.Join(err, errors.New("job runner did not stop within the shutdown timeout"))
	}
	hardStop()
	_ = srv.Close()
	// A job that ignores the cancellation is abandoned rather than holding the exit: its lease
	// expires and the queue runs it again (at-least-once delivery).
	select {
	case <-jobsDone:
	case <-time.After(opts.JobStopTimeout):
		a.Logger.ErrorContext(ctx, "job runner abandoned: a job did not stop after its cancellation",
			slog.Duration("timeout", opts.JobStopTimeout))
	}
	if a.VoiceNode != nil {
		if closeErr := a.VoiceNode.Close(graceCtx); closeErr != nil {
			a.Logger.WarnContext(ctx, "the voice media node did not leave the registry", slog.Any("error", closeErr))
		}
	}
	a.shutDownStreams(graceCtx)
	if err == nil {
		a.Logger.InfoContext(ctx, "stopped")
	}
	return err
}

// voiceDrainReserve is the part of the shutdown timeout that a draining media node leaves to the
// requests, at most a fifth of it.
const voiceDrainReserve = 5 * time.Second

// mediaDescriber is the media processor of the plugins, whose Run asks the plugin of images for its formats until ctx
// ends.
type mediaDescriber interface {
	Run(ctx context.Context)
}

// How a process runs the jobs, as its log line "started" says: jobsRunPull runs the job runner,
// which logs "job runner started" once the domains are verified; jobsRunPush runs them on the
// requests of the queue service (queue = cloudtasks or sqs); jobsRunNone, the web role, runs none.
const (
	jobsRunPull = "pull"
	jobsRunPush = "push"
	jobsRunNone = "none"
)

// domainsSettled waits until the domains are verified or the shutdown starts, and reports which.
func domainsSettled(verified, stop <-chan struct{}) bool {
	select {
	case <-verified:
		return true
	case <-stop:
		return false
	}
}

// afterDomainsVerified prepares what the first requests and jobs of the process expect. None of it
// is a reason not to start: each logs its failure, and the next start, or the first use, does it.
func (a *App) afterDomainsVerified(ctx context.Context) {
	ctx, span := kernel.TracerOrNop(a.Tracer).Start(ctx, StartupSpan, kernel.Attrs{})
	defer span.End("")
	// A new version may add permissions that the built-in admin role must hold (ADR-0058 §4).
	// Every role does this, so an upgrade needs no manual step whichever process starts first;
	// the transaction is short and idempotent, and concurrent starts converge on the same rows.
	if err := a.Identity.EnsureBuiltinRoles(ctx); err != nil {
		a.Logger.WarnContext(ctx, "built-in roles not ensured yet", slog.Any("error", err))
	}
	if a.Config.Role.ServesAPI() {
		// The authorization server also registers the web client on its first request.
		if err := a.Identity.EnsureWebClient(ctx); err != nil {
			a.Logger.WarnContext(ctx, "web client not registered yet", slog.Any("error", err))
		}
	}
	// The media proxy's key is generated on the first start and read on the others.
	if err := a.MediaProxy.LoadKeys(ctx); err != nil {
		a.Logger.WarnContext(ctx, "media proxy key not loaded yet", slog.Any("error", err))
	}
}

// sideServer is a listener beside the public one: the Prometheus scrape, the profiles.
type sideServer struct {
	srv *http.Server
	ln  net.Listener
}

// serveMetrics listens on metrics_listen (or ln) for GET /metrics when the App has a scrape, and
// returns nil otherwise. The metrics are never served on the public listener (ADR-0055 §2).
func (a *App) serveMetrics(ctx context.Context, ln net.Listener) (*sideServer, error) {
	if a.metricsHandler == nil {
		if ln != nil {
			_ = ln.Close()
		}
		return nil, nil
	}
	if ln == nil {
		var err error
		if ln, err = (&net.ListenConfig{}).Listen(ctx, "tcp", a.Config.MetricsListen); err != nil {
			return nil, fmt.Errorf("listen for metrics: %w", err)
		}
	}
	mux := http.NewServeMux()
	mux.Handle("GET "+PathMetrics, a.metricsHandler)
	a.Logger.InfoContext(ctx, "serving metrics", slog.String("addr", ln.Addr().String()))
	return &sideServer{
		srv: &http.Server{
			Handler: mux, ReadHeaderTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second,
			ErrorLog: slog.NewLogLogger(a.Logger.Handler(), slog.LevelWarn),
		},
		ln: ln,
	}, nil
}

// goJob runs fn in a goroutine of kernel.Go named name that wg waits for.
func goJob(ctx context.Context, wg *sync.WaitGroup, name string, reporter kernel.ErrorReporter, fn func(ctx context.Context)) {
	wg.Add(1)
	kernel.Go(ctx, name, reporter, func(ctx context.Context) {
		defer wg.Done()
		fn(ctx)
	})
}
