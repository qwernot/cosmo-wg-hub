package api

import (
	"net/http"

	"wghub/internal/service"
)

func (s *Server) handleListBridgeHubs(w http.ResponseWriter, r *http.Request) {
	hubs, err := s.svc.ListBridgeHubs(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, hubs)
}

func (s *Server) handleCreateBridgeHub(w http.ResponseWriter, r *http.Request) {
	var in service.BridgeHubCreateInput
	if err := decodeBody(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.svc.CreateBridgeHub(r.Context(), in, actorOf(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleAddBridgeSpoke(w http.ResponseWriter, r *http.Request) {
	hubID, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var in service.BridgeSpokeInput
	if err := decodeBody(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.svc.AddBridgeSpoke(r.Context(), hubID, in, actorOf(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleBridgeSpokeInvite(w http.ResponseWriter, r *http.Request) {
	peerID, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.svc.GetBridgeSpokeInvite(r.Context(), peerID, actorOf(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleImportBridgeInvite(w http.ResponseWriter, r *http.Request) {
	var in service.BridgeImportInput
	if err := decodeBody(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.svc.ImportBridgeInvite(r.Context(), in, actorOf(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleBridgeRoutes(w http.ResponseWriter, r *http.Request) {
	pub := r.URL.Query().Get("pub")
	sig := r.URL.Query().Get("sig")
	routes, err := s.svc.BridgeRoutesForSpoke(r.Context(), pub, sig)
	if err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"allowed_ips": routes})
}
