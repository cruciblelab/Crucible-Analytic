package web

import (
	"net/http"

	"github.com/cruciblelab/crucible-analytic/internal/devgate"
	"github.com/cruciblelab/crucible-analytic/internal/panel"
)

// askGate checks the developer password typed on this request.
//
// The only place this package asks the gate, held by
// invariants.TestTheDeveloperPasswordIsAskedInOnePlace: who may spend a
// guess and which address goes on the record are decided in
// panel.GateRequest, not form by form.
func (s *Server) askGate(r *http.Request, access panel.Access, actions ...string) devgate.Result {
	if s.Gate == nil {
		return devgate.Result{Decision: devgate.DecisionNotConfigured}
	}
	return s.Gate.Verify(r.Context(), panel.GateRequest(access, r, s.clientAddr(r), actions...))
}
