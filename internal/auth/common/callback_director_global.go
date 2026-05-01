package common

import (
	"context"
	"fmt"
	"sync"

	log "github.com/sirupsen/logrus"
)

var (
	globalDirector   *CallbackDirector
	globalDirectorMu sync.Mutex
)

// GlobalCallbackDirector returns the global CallbackDirector instance.
// Returns nil if InitGlobalCallbackDirector has not been called.
func GlobalCallbackDirector() *CallbackDirector {
	globalDirectorMu.Lock()
	defer globalDirectorMu.Unlock()
	return globalDirector
}

// InitGlobalCallbackDirector initialises the global CallbackDirector singleton.
// It starts the Director immediately. Panics on start failure (fail-fast).
// Safe to call multiple times; subsequent calls return the existing instance.
func InitGlobalCallbackDirector(config CallbackDirectorConfig) *CallbackDirector {
	globalDirectorMu.Lock()
	defer globalDirectorMu.Unlock()

	if globalDirector != nil {
		return globalDirector
	}

	director := NewCallbackDirector(config)
	port, err := director.Start()
	if err != nil {
		panic(fmt.Sprintf("callback director: start failed: %v", err))
	}

	log.Infof("Callback Director initialised on port %d", port)
	globalDirector = director
	return director
}

// ShutdownGlobalCallbackDirector gracefully shuts down the global Director.
// Safe to call multiple times; subsequent calls are no-ops.
func ShutdownGlobalCallbackDirector(ctx context.Context) error {
	globalDirectorMu.Lock()
	director := globalDirector
	globalDirector = nil
	globalDirectorMu.Unlock()

	if director == nil {
		return nil
	}
	return director.Shutdown(ctx)
}
