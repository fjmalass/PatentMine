package api

import (
	"net/http"

	"patentmine/internal/domain"
	"patentmine/internal/proto"
)

func patentFromPath(w http.ResponseWriter, r *http.Request) (domain.PatentNumber, bool) {
	number, err := domain.ParsePatentNumber(r.PathValue("number"))
	if err != nil {
		badRequest(w, "invalid patent number: "+err.Error())
		return number, false
	}
	return number, true
}

func (s *Server) handleValidationList(w http.ResponseWriter, r *http.Request) {
	number, ok := patentFromPath(w, r)
	if !ok {
		return
	}
	var res proto.PatentValidationResult
	s.call(w, r, proto.MethodValidationList, proto.PatentValidationParams{PatentNumber: number.String()}, &res)
}

func (s *Server) handleValidationFetchEPO(w http.ResponseWriter, r *http.Request) {
	number, ok := patentFromPath(w, r)
	if !ok {
		return
	}
	var res proto.PatentValidationResult
	s.call(w, r, proto.MethodValidationFetchEPO, proto.PatentValidationParams{PatentNumber: number.String()}, &res)
}

func (s *Server) handleValidationSet(w http.ResponseWriter, r *http.Request) {
	number, ok := patentFromPath(w, r)
	if !ok {
		return
	}
	var body proto.PatentValidationSetParams
	if !decodeBody(w, r, &body) {
		return
	}
	body.PatentNumber = number.String()
	var res proto.PatentValidationResult
	s.call(w, r, proto.MethodValidationSet, body, &res)
}

func (s *Server) handleRenewalTrack(w http.ResponseWriter, r *http.Request) {
	number, ok := patentFromPath(w, r)
	if !ok {
		return
	}
	var body proto.TrackRenewalsParams
	if r.Body != nil && r.ContentLength != 0 {
		if !decodeBody(w, r, &body) {
			return
		}
	}
	body.PatentNumber = number.String()
	var res proto.DeadlineListResult
	s.call(w, r, proto.MethodTrackRenewals, body, &res)
}

func (s *Server) handleRenewalUntrack(w http.ResponseWriter, r *http.Request) {
	number, ok := patentFromPath(w, r)
	if !ok {
		return
	}
	var res struct{}
	s.call(w, r, proto.MethodUntrackRenewals, proto.UntrackRenewalsParams{PatentNumber: number.String()}, &res)
}

func (s *Server) handleDeadlineList(w http.ResponseWriter, r *http.Request) {
	var res proto.DeadlineListResult
	s.call(w, r, proto.MethodDeadlineList, nil, &res)
}
