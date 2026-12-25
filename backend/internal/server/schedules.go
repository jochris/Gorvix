package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jochris/gorvix/backend/internal/console"
	"github.com/jochris/gorvix/backend/internal/database"

	"github.com/labstack/echo/v4"
)

// scheduleRequest is the create/patch body. Pointer fields tell an
// absent field (keep the current value on PATCH, default on create)
// apart from an explicit empty/false one.
type scheduleRequest struct {
	Name    *string `json:"name"`
	Cron    *string `json:"cron"`
	Action  *string `json:"action"`
	Command *string `json:"command"`
	Enabled *bool   `json:"enabled"`
}

var scheduleActions = map[string]bool{
	database.ScheduleRestart: true,
	database.ScheduleStart:   true,
	database.ScheduleStop:    true,
	database.ScheduleBackup:  true,
	database.ScheduleCommand: true,
}

// validateSchedule checks a merged schedule and normalizes it in place:
// the command is only kept for the command action.
func validateSchedule(sch *database.Schedule) error {
	sch.Name = strings.TrimSpace(sch.Name)
	if sch.Name == "" {
		return errors.New("nama schedule wajib diisi")
	}
	if len(sch.Name) > 100 {
		return errors.New("nama schedule maksimal 100 karakter")
	}
	sch.Cron = strings.TrimSpace(sch.Cron)
	if _, err := parseCron(sch.Cron); err != nil {
		return err
	}
	sch.Action = strings.TrimSpace(sch.Action)
	if !scheduleActions[sch.Action] {
		return errors.New("action harus salah satu dari: restart, start, stop, backup, command")
	}
	sch.Command = strings.TrimRight(sch.Command, "\r\n")
	if sch.Action == database.ScheduleCommand {
		if strings.TrimSpace(sch.Command) == "" {
			return errors.New("command wajib diisi untuk action command")
		}
		if len(sch.Command) > maxCommandLength {
			return errors.New("command terlalu panjang")
		}
	} else {
		sch.Command = ""
	}
	return nil
}

func (s *Server) listSchedulesHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permSchedule)
	if !ok {
		return nil
	}
	schedules, err := s.db.ListSchedules(srv.ID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat schedule"})
	}
	return c.JSON(http.StatusOK, map[string]any{"schedules": schedules})
}

func (s *Server) createScheduleHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permSchedule)
	if !ok {
		return nil
	}
	var req scheduleRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	sch := database.Schedule{ServerID: srv.ID, Enabled: true}
	applyScheduleRequest(&sch, req)
	if err := validateSchedule(&sch); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	created, err := s.db.CreateSchedule(sch)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat schedule"})
	}
	return c.JSON(http.StatusCreated, map[string]any{"schedule": created})
}

func applyScheduleRequest(sch *database.Schedule, req scheduleRequest) {
	if req.Name != nil {
		sch.Name = *req.Name
	}
	if req.Cron != nil {
		sch.Cron = *req.Cron
	}
	if req.Action != nil {
		sch.Action = *req.Action
	}
	if req.Command != nil {
		sch.Command = *req.Command
	}
	if req.Enabled != nil {
		sch.Enabled = *req.Enabled
	}
}

// loadSchedule loads the :sid schedule of an already ownership-checked
// server, writing the error response itself when it cannot.
func (s *Server) loadSchedule(c echo.Context, srv database.Server) (database.Schedule, bool) {
	id, err := strconv.ParseInt(c.Param("sid"), 10, 64)
	if err != nil || id <= 0 {
		_ = c.JSON(http.StatusNotFound, map[string]string{"error": "schedule tidak ditemukan"})
		return database.Schedule{}, false
	}
	sch, err := s.db.GetSchedule(srv.ID, id)
	if errors.Is(err, database.ErrNotFound) {
		_ = c.JSON(http.StatusNotFound, map[string]string{"error": "schedule tidak ditemukan"})
		return database.Schedule{}, false
	}
	if err != nil {
		_ = c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat schedule"})
		return database.Schedule{}, false
	}
	return sch, true
}

func (s *Server) patchScheduleHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permSchedule)
	if !ok {
		return nil
	}
	sch, ok := s.loadSchedule(c, srv)
	if !ok {
		return nil
	}
	var req scheduleRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	applyScheduleRequest(&sch, req)
	if err := validateSchedule(&sch); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	if err := s.db.UpdateSchedule(sch); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memperbarui schedule"})
	}
	updated, err := s.db.GetSchedule(srv.ID, sch.ID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat schedule"})
	}
	return c.JSON(http.StatusOK, map[string]any{"schedule": updated})
}

func (s *Server) deleteScheduleHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permSchedule)
	if !ok {
		return nil
	}
	sch, ok := s.loadSchedule(c, srv)
	if !ok {
		return nil
	}
	if err := s.db.DeleteSchedule(srv.ID, sch.ID); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menghapus schedule"})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// schedulerLoop wakes at the top of every minute (host timezone) and
// runs the schedules due that minute. Minutes missed while the backend
// was down are not caught up.
func (s *Server) schedulerLoop() {
	for {
		now := time.Now()
		next := now.Truncate(time.Minute).Add(time.Minute)
		time.Sleep(time.Until(next) + 50*time.Millisecond)
		s.runDueSchedules(time.Now())
	}
}

// runDueSchedules runs every enabled schedule whose cron matches now's
// minute (host timezone) and that has not already run in that minute,
// recording last_run_at and last_status ("ok" or "error: ...") for each.
// It is separate from the loop so tests can drive it with a fixed time.
func (s *Server) runDueSchedules(now time.Time) {
	s.scheduleMu.Lock()
	defer s.scheduleMu.Unlock()
	now = now.In(time.Local)
	schedules, err := s.db.ListEnabledSchedules()
	if err != nil {
		return
	}
	for _, sch := range schedules {
		spec, err := parseCron(sch.Cron)
		if err != nil || !spec.matches(now) {
			continue
		}
		if sch.LastRunAt != nil && sameMinute(*sch.LastRunAt, now) {
			continue
		}
		status := "ok"
		if err := s.runScheduleAction(sch); err != nil {
			status = "error: " + err.Error()
		}
		_ = s.db.RecordScheduleRun(sch.ID, now, status)
	}
}

func sameMinute(a, b time.Time) bool {
	a, b = a.In(time.Local), b.In(time.Local)
	return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day() &&
		a.Hour() == b.Hour() && a.Minute() == b.Minute()
}

// runScheduleAction executes one schedule against its server's fresh row.
func (s *Server) runScheduleAction(sch database.Schedule) error {
	srv, err := s.db.GetServer(sch.ServerID)
	if err != nil {
		return errors.New("server tidak ditemukan")
	}
	switch sch.Action {
	case database.ScheduleStart:
		if srv.Status == database.StatusRunning {
			return errors.New("server sudah berjalan")
		}
		return s.startServer(srv)
	case database.ScheduleStop:
		return s.stopServer(srv)
	case database.ScheduleRestart:
		if err := s.stopServer(srv); err != nil {
			return err
		}
		srv.Status = database.StatusStopped
		return s.startServer(srv)
	case database.ScheduleBackup:
		_, err := s.createBackup(srv, "")
		return err
	case database.ScheduleCommand:
		if err := s.sendConsoleCommand(srv, sch.Command); err != nil {
			return fmt.Errorf("gagal mengirim command: %w", err)
		}
		s.console.Broadcast(srv.ID, console.Line{Stream: "command", Text: sch.Command})
		return nil
	default:
		return fmt.Errorf("action schedule tidak dikenal: %s", sch.Action)
	}
}
