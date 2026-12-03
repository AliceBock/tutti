package main

import (
	"context"
	"sync"
	"time"

	runtimeprep "github.com/tutti-os/tutti/packages/agent/runtimeprep"
	browsersvc "github.com/tutti-os/tutti/services/tuttid/service/browser"
	computersvc "github.com/tutti-os/tutti/services/tuttid/service/computer"
)

const (
	computerUseReadyCacheTTL       = 5 * time.Minute
	computerUseUnavailableCacheTTL = 15 * time.Second
	browserUseReadyCacheTTL        = 30 * time.Second
	browserUseUnavailableCacheTTL  = 5 * time.Second
)

func configureAgentRuntimeAvailability(
	preparer *runtimeprep.DefaultPreparer,
	browserService *browsersvc.Service,
	computerService *computersvc.Service,
) {
	preparer.ComputerUseAvailable = newCachedAvailabilityProbe(
		computerUseReadyCacheTTL,
		computerUseUnavailableCacheTTL,
		time.Now,
		func() bool {
			return runtimeprep.ComputerUseDefaultEnabled() && computerService != nil && computerService.CheckReady(context.Background()) == nil
		},
	)
	preparer.BrowserUseAvailable = newCachedAvailabilityProbe(
		browserUseReadyCacheTTL,
		browserUseUnavailableCacheTTL,
		time.Now,
		func() bool {
			return runtimeprep.BrowserUseDefaultEnabled() && browserService != nil && browserService.CheckReady() == nil
		},
	)
}

func newCachedAvailabilityProbe(
	readyTTL time.Duration,
	unavailableTTL time.Duration,
	now func() time.Time,
	probe func() bool,
) func() bool {
	if now == nil {
		now = time.Now
	}
	var (
		mu        sync.Mutex
		cached    bool
		value     bool
		expiresAt time.Time
		inFlight  chan struct{}
	)
	return func() bool {
		for {
			mu.Lock()
			if cached && now().Before(expiresAt) {
				result := value
				mu.Unlock()
				return result
			}
			if inFlight != nil {
				wait := inFlight
				mu.Unlock()
				<-wait
				continue
			}
			done := make(chan struct{})
			inFlight = done
			mu.Unlock()

			result := probe()
			ttl := unavailableTTL
			if result {
				ttl = readyTTL
			}
			checkedAt := now()

			mu.Lock()
			cached = true
			value = result
			expiresAt = checkedAt.Add(ttl)
			inFlight = nil
			close(done)
			mu.Unlock()
			return result
		}
	}
}
