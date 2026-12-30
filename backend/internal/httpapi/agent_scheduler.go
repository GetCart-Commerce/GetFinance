package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/agent"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/scheduler"
)

func (s *Server) handleListAgentConversations(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	convs, err := s.agentSvc.ListConversations(r.Context(), currentUser(r).ID, lid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": convs})
}

func (s *Server) handleGetAgentConversation(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	cid, err := uuid.Parse(chi.URLParam(r, "convID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid conversation id")
		return
	}
	conv, msgs, err := s.agentSvc.GetConversation(r.Context(), currentUser(r).ID, lid, cid)
	if err != nil {
		if errors.Is(err, agent.ErrConversationNotFound) {
			writeError(w, http.StatusNotFound, "conversation not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": conv, "messages": msgs})
}

func (s *Server) handleDeleteAgentConversation(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	cid, err := uuid.Parse(chi.URLParam(r, "convID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid conversation id")
		return
	}
	if err := s.agentSvc.DeleteConversation(r.Context(), currentUser(r).ID, lid, cid); err != nil {
		if errors.Is(err, agent.ErrConversationNotFound) {
			writeError(w, http.StatusNotFound, "conversation not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleAgentChat(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	var in struct {
		ConversationID *uuid.UUID `json:"conversation_id"`
		Message        string     `json:"message"`
		Mode           string     `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(in.Message) == "" {
		writeError(w, http.StatusBadRequest, "message is required")
		return
	}
	resp, err := s.agentSvc.Chat(r.Context(), agent.ChatInput{
		LedgerID:       lid,
		UserID:         currentUser(r).ID,
		ConversationID: in.ConversationID,
		Message:        in.Message,
		Mode:           in.Mode,
	})
	if err != nil {
		if errors.Is(err, agent.ErrConversationNotFound) {
			writeError(w, http.StatusNotFound, "conversation not found")
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error":           err.Error(),
			"conversation_id": resp.ConversationID,
			"reply":           resp.Reply,
			"tool_steps":      resp.ToolSteps,
			"entries_created": resp.EntriesCreated,
			"entries_staged":  resp.EntriesStaged,
		})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListStagedEntries(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "pending"
	}
	items, err := s.agentSvc.ListStagedEntries(r.Context(), lid, status)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"staged_entries": items})
}

func (s *Server) handleApproveStagedEntry(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	sid, err := uuid.Parse(chi.URLParam(r, "stagedID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid staged entry id")
		return
	}
	staged, entry, err := s.agentSvc.ApproveStagedEntry(r.Context(), lid, currentUser(r).ID, sid)
	if err != nil {
		if errors.Is(err, agent.ErrStagedNotFound) {
			writeError(w, http.StatusNotFound, "staged entry not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"staged_entry": staged, "entry": entry})
}

func (s *Server) handleApproveAllStagedEntries(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	res, err := s.agentSvc.ApproveAllStagedEntries(r.Context(), lid, currentUser(r).ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRejectStagedEntry(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	sid, err := uuid.Parse(chi.URLParam(r, "stagedID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid staged entry id")
		return
	}
	staged, err := s.agentSvc.RejectStagedEntry(r.Context(), lid, currentUser(r).ID, sid)
	if err != nil {
		if errors.Is(err, agent.ErrStagedNotFound) {
			writeError(w, http.StatusNotFound, "staged entry not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"staged_entry": staged})
}

// --- Human Schedule Endpoints (Read, Stop/Pause, Delete ONLY) ---

func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	items, err := s.schedSvc.ListSchedules(r.Context(), lid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedules": items})
}

func (s *Server) handleListScheduleRuns(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	sid, err := uuid.Parse(chi.URLParam(r, "scheduleID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid schedule id")
		return
	}
	runs, err := s.schedSvc.ListRuns(r.Context(), lid, sid, 25)
	if err != nil {
		if errors.Is(err, scheduler.ErrScheduleNotFound) {
			writeError(w, http.StatusNotFound, "schedule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) handleStopSchedule(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	sid, err := uuid.Parse(chi.URLParam(r, "scheduleID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid schedule id")
		return
	}
	sc, err := s.schedSvc.PauseSchedule(r.Context(), lid, sid)
	if err != nil {
		if errors.Is(err, scheduler.ErrScheduleNotFound) {
			writeError(w, http.StatusNotFound, "schedule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedule": sc})
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	sid, err := uuid.Parse(chi.URLParam(r, "scheduleID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid schedule id")
		return
	}
	if err := s.schedSvc.DeleteSchedule(r.Context(), lid, sid); err != nil {
		if errors.Is(err, scheduler.ErrScheduleNotFound) {
			writeError(w, http.StatusNotFound, "schedule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
