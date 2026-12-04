package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"

	"app/internal/releaseagent"
	"app/internal/shopmodules"
)

func (s *updateSupervisor) updateModuleReadiness(w http.ResponseWriter, r *http.Request) {
	var change releaseagent.ModuleReadinessChange
	if releaseagent.Decode(r.Body, &change) != nil || !change.Valid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if !s.accepting() || s.units.managedModules[change.ID] == "" {
		w.WriteHeader(http.StatusConflict)
		return
	}
	spec, err := readDeploymentEnv(s.env)
	if err != nil || s.units.moduleRoot != spec.values[shopmodules.RootEnv] {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	err = shopmodules.SetRequired(s.units.moduleRoot, change)
	switch {
	case errors.Is(err, shopmodules.ErrReadinessConflict):
		w.WriteHeader(http.StatusConflict)
	case err != nil:
		fmt.Fprintln(os.Stderr, err)
		w.WriteHeader(http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
