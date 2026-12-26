package main

import (
	"aegis-intelligence/pkg/release"
	"aegis/core/commitment"
	"aegis/internal/api"
	"aegis/internal/app"
	"aegis/internal/intelligence"
	"aegis/transport/auth"
	"aegis/transport/protocol"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

func runGuardLab(input io.Reader, output io.Writer) error {
	root, err := os.MkdirTemp("", "aegis-guard-lab-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	// Requests arrive serially over the child process's private standard I/O.
	var offset time.Duration
	host, err := app.NewGuardLab(filepath.Join(root, "config.json"), func() time.Time {
		return time.Now().Add(offset)
	})
	if err != nil {
		return err
	}
	defer host.Stop(context.Background())
	if err := host.DNS.StartIsolated(context.Background()); err != nil {
		return err
	}
	if exe, err := os.Executable(); err == nil {
		loadLabFeed(host, filepath.Dir(filepath.Dir(exe)))
	}
	handler := api.New(host)
	handler.SetState("RUNNING")
	principal := auth.Principal{ID: "guard-lab", Authenticated: true, Interactive: true, Administrator: true, Elevated: true}
	for {
		frame, err := protocol.ReadFrame(input)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		request, invalid := protocol.Parse(frame)
		var response protocol.Response
		switch {
		case invalid != nil:
			response = protocol.Failure("", invalid.Code, invalid.Message)
		case request.Operation == "lab.advanceCooldown":
			g, version := host.CommitmentSnapshot()
			var empty struct{}
			if protocol.Decode(request.Payload, &empty) != nil || g.State != commitment.Cooldown ||
				g.PendingVersion != version || !host.GuardTime().Before(g.ReadyAt) {
				response = protocol.Failure(request.RequestID, "INVALID_ARGUMENT", "No waiting test cooldown to advance.")
			} else {
				offset += g.ReadyAt.Sub(host.GuardTime())
				response = protocol.Response{ProtocolVersion: protocol.Version, RequestID: request.RequestID, Success: true, Result: map[string]bool{"advanced": true}}
			}
		case request.Operation == "network.getStatus":
			var empty struct{}
			if protocol.Decode(request.Payload, &empty) != nil {
				response = protocol.Failure(request.RequestID, "INVALID_ARGUMENT", "Empty payload required")
			} else {
				response = protocol.Response{ProtocolVersion: protocol.Version, RequestID: request.RequestID, Success: true,
					Result: map[string]any{"state": "ISOLATED", "reason_code": "LAB_LOOPBACK_ONLY", "verified": false, "system_dns_configured": false, "recovery_required": false}}
			}
		case protocol.NetworkOperation(request.Operation) || request.Operation == "intelligence.update" || request.Operation == "intelligence.checkForUpdates" || request.Operation == "safesearch.verify":
			response = protocol.Failure(request.RequestID, "UNSUPPORTED", "This operation is unavailable in the isolated test backend.")
		default:
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			response = handler.Handle(ctx, principal, request)
			cancel()
		}
		if err := protocol.WriteFrame(output, response); err != nil {
			return err
		}
	}
}

func loadLabFeed(host *app.Host, packageRoot string) {
	if _, err := os.Stat(filepath.Join(packageRoot, "intelligence", "CURRENT.json")); err != nil {
		return
	}
	key, err := os.Open(filepath.Join(packageRoot, "verification.pub"))
	if err != nil {
		return
	}
	defer key.Close()
	data, err := io.ReadAll(io.LimitReader(key, 4097))
	if err != nil || len(data) > 4096 {
		return
	}
	public, err := release.Public(string(data))
	if err != nil {
		return
	}
	manager, err := intelligence.New(filepath.Join(packageRoot, "intelligence"), intelligence.Trust{
		Repository: "SP2502/Aegis_Database", KeyID: release.KeyID(public), PublicKey: string(data),
	})
	if err == nil {
		host.Intelligence = manager
		host.Engine.SetCategorySource(manager)
	}
}
