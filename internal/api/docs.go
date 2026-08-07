package api

import (
	"context"
	"net/http"
	"strings"

	"patentmine/internal/proto"
)

func (s *Server) handleDocsList(w http.ResponseWriter, r *http.Request) {
	var res proto.DocsListResult
	s.call(w, r, proto.MethodDocsList, nil, &res)
}

func (s *Server) handleDocsGet(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.PathValue("id"), "/")
	if wantsDocHTML(r) {
		ctx, cancel := context.WithTimeout(r.Context(), apiCallTimeout)
		defer cancel()
		var res proto.DocsRenderHTMLResult
		if err := s.client.Call(ctx, proto.MethodDocsRenderHTML, proto.DocsRenderHTMLParams{ID: id}, &res); err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(res.HTML))
		return
	}
	var res proto.DocsGetResult
	s.call(w, r, proto.MethodDocsGet, proto.DocsGetParams{ID: id, Mode: r.URL.Query().Get("mode")}, &res)
}

func wantsDocHTML(r *http.Request) bool {
	q := r.URL.Query()
	if strings.EqualFold(q.Get("format"), "html") || strings.EqualFold(q.Get("mode"), "html") {
		return true
	}
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html") && q.Get("mode") == ""
}
