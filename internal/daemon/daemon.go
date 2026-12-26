// Package daemon coordinates the Core and local control host; no frontend dependency.
package daemon

import (
	"aegis/bridge/networking"
	"aegis/internal/api"
	"aegis/internal/app"
	"aegis/internal/config"
	"aegis/internal/events"
	"aegis/transport/local"
	"aegis/transport/server"
	"context"
	"errors"
	"time"
)

type Runtime struct {
	Host   *app.Host
	API    *api.Handler
	Server *server.Server
	cancel context.CancelFunc
	// stopResume ends DNS reattachment and waits for any attempt in progress.
	stopResume func()
}

func Start(ctx context.Context, path, endpoint string, override func(*config.Config)) (*Runtime, error) {
	return start(ctx, path, endpoint, override, false)
}

// StartService restores any separately authorized Windows DNS attachment.
func StartService(ctx context.Context, path string) (*Runtime, error) {
	return start(ctx, path, local.ServicePipe, nil, true)
}

func start(ctx context.Context, path, endpoint string, override func(*config.Config), resumeDNS bool) (*Runtime, error) {
	run, cancel := context.WithCancel(ctx)
	h, e := app.NewManaged(path, override)
	if e != nil {
		cancel()
		return nil, e
	}
	cleanup := func() {
		cancel()
		stop, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		h.Stop(stop)
	}
	if e = h.Start(run); e != nil {
		cleanup()
		return nil, e
	}
	l, e := local.Listen(endpoint)
	if e != nil {
		cleanup()
		return nil, e
	}
	if resumeDNS {
		resume, done := context.WithTimeout(run, 100*time.Second)
		if e = h.Network.Resume(resume); e != nil {
			h.Events.Add(events.Event{Type: "network.resume_failed", At: time.Now().UTC(), FeatureID: "P10", ReasonCode: h.Network.Status().ReasonCode})
		}
		done()
	}
	stopResume := func() {}
	if resumeDNS {
		retry, stopRetry := context.WithCancel(run)
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			h.Network.KeepResumed(retry, 3*time.Second, func(s networking.Status) {
				h.Events.Add(events.Event{Type: "network.resume_state", At: time.Now().UTC(), FeatureID: "P10", ReasonCode: s.ReasonCode})
			})
		}()
		stopResume = func() { stopRetry(); <-stopped }
	}
	handler := api.New(h)
	ipc := server.New(l, handler, local.Authenticate)
	ipc.Start(run)
	handler.SetState("RUNNING")
	h.Events.Add(events.Event{Type: "service.started", At: time.Now().UTC(), FeatureID: "P10", ReasonCode: "CONTROL_HOST_STARTED"})
	return &Runtime{h, handler, ipc, cancel, stopResume}, nil
}
func (r *Runtime) Stop(ctx context.Context) error {
	r.API.SetState("STOP_PENDING")
	r.Host.Events.Add(events.Event{Type: "service.stopping", At: time.Now().UTC(), FeatureID: "P10", ReasonCode: "CONTROL_HOST_STOPPING"})
	e := r.Server.Stop(ctx)
	// Must finish before the Host restores DNS, or it could reattach on exit.
	r.stopResume()
	e = errors.Join(e, r.Host.Stop(ctx))
	if e == nil {
		r.cancel()
	}
	if e == nil {
		r.API.SetState("STOPPED")
	}
	return e
}
func (r *Runtime) Done() <-chan struct{} { return r.Server.Done() }
