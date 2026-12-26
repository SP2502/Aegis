//go:build ignore

// Explicit local fixture workload; no public DNS, IPC or system configuration changes.
package main

import (
	"aegis/internal/app"
	"aegis/internal/config"
	"context"
	"encoding/json"
	"fmt"
	wire "github.com/miekg/dns"
	"net"
	"os"
	"runtime"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	udp, err := net.ListenPacket("udp", tcp.Addr().String())
	if err != nil {
		tcp.Close()
		return err
	}
	handler := wire.HandlerFunc(func(w wire.ResponseWriter, q *wire.Msg) {
		r := new(wire.Msg)
		r.SetReply(q)
		h := q.Question[0]
		r.Answer = []wire.RR{&wire.A{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeA, Class: wire.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.8")}}
		w.WriteMsg(r)
	})
	ready1, ready2 := make(chan struct{}), make(chan struct{})
	u := &wire.Server{PacketConn: udp, Handler: handler, NotifyStartedFunc: func() { close(ready1) }}
	v := &wire.Server{Listener: tcp, Handler: handler, NotifyStartedFunc: func() { close(ready2) }}
	go u.ActivateAndServe()
	go v.ActivateAndServe()
	<-ready1
	<-ready2
	defer u.Shutdown()
	defer v.Shutdown()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	address := listener.Addr().String()
	listener.Close()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	c := config.Default()
	c.DNS.Listen = address
	c.DNS.Upstream = tcp.Addr().String()
	c.SafeSearch.Enabled = true
	c.SafeSearch.Providers = []string{"google", "bing"}
	started := time.Now()
	host, err := app.New(c)
	if err != nil {
		return err
	}
	defer host.Stop(context.Background())
	if err = host.Start(context.Background()); err != nil {
		return err
	}
	startup := time.Since(started)
	q := new(wire.Msg)
	q.SetQuestion("www.google.com.", wire.TypeA)
	client := &wire.Client{Timeout: time.Second}
	load := time.Now()
	for i := 0; i < 10000; i++ {
		r, _, e := client.Exchange(q, host.DNS.Address())
		if e != nil || r.Rcode != 0 {
			return fmt.Errorf("local request failed")
		}
	}
	elapsed := time.Since(load)
	runtime.GC()
	runtime.ReadMemStats(&after)
	cache := host.DNS.TargetCacheStatus()
	stopped := time.Now()
	if err = host.Stop(context.Background()); err != nil {
		return err
	}
	shutdown := time.Since(stopped)
	return json.NewEncoder(os.Stdout).Encode(map[string]any{
		"scope":      "Linux/portable in-process fake upstream; no dataset or native service",
		"startup_ns": startup.Nanoseconds(), "shutdown_ns": shutdown.Nanoseconds(), "requests": 10000, "mean_local_udp_rtt_ns": elapsed.Nanoseconds() / 10000,
		"heap_alloc_before": before.HeapAlloc, "heap_alloc_after_traffic_gc": after.HeapAlloc, "heap_sys_after": after.HeapSys, "stack_inuse_after": after.StackInuse, "goroutines_after_host_stop": runtime.NumGoroutine(), "target_cache": cache,
		"private_process_memory": "UNMEASURED", "idle_cpu": "UNMEASURED", "startup_update_peak_memory": "UNMEASURED",
	})
}
