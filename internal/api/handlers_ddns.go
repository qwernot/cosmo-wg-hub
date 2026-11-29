package api

import (
	"context"
	"net/http"
	"time"

	"wghub/internal/service"
)

func (s *Server) handleDDNSOverview(w http.ResponseWriter, r *http.Request) {
	ov, err := s.svc.DDNS.Overview(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleDDNSSave(w http.ResponseWriter, r *http.Request) {
	var in service.DDNSConfig
	if err := decodeBody(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := s.svc.DDNS.SaveConfig(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDDNSRun(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Force bool `json:"force"`
	}
	_ = decodeBody(r, &in)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		s.svc.DDNS.RunOnce(ctx, in.Force)
	}()
	writeJSON(w, http.StatusOK, map[string]bool{"triggered": true})
}

func (s *Server) handleDDNSApplyEndpoint(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Domain string `json:"domain"`
		Port   int    `json:"port"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ep, err := s.svc.ApplyDDNSEndpoint(r.Context(), in.Domain, in.Port, actorOf(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"server_endpoint": ep})
}
