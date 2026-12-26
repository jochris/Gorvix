package server

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jochris/gorvix/backend/internal/files"

	"github.com/labstack/echo/v4"
)

func (s *Server) fileManager(c echo.Context, perm string) *files.Manager {
	srv, _, ok := s.loadServerPerm(c, perm)
	if !ok {
		return nil
	}
	return &files.Manager{Root: srv.Workdir}
}

func fileError(c echo.Context, err error) error {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, files.ErrInvalidPath), errors.Is(err, files.ErrBinary),
		errors.Is(err, files.ErrIsDir), errors.Is(err, files.ErrNotDir),
		errors.Is(err, files.ErrInvalidArchive):
		status = http.StatusBadRequest
	case errors.Is(err, files.ErrProtected):
		status = http.StatusForbidden
	case errors.Is(err, files.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, files.ErrExists):
		status = http.StatusConflict
	case errors.Is(err, files.ErrTooLarge):
		status = http.StatusRequestEntityTooLarge
	}
	return c.JSON(status, map[string]string{"error": err.Error()})
}

func (s *Server) listFiles(c echo.Context) error {
	m := s.fileManager(c, permFilesRead)
	if m == nil {
		return nil
	}
	dir, entries, err := m.List(c.QueryParam("path"))
	if err != nil {
		return fileError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"path": dir, "entries": entries})
}

func (s *Server) readFile(c echo.Context) error {
	m := s.fileManager(c, permFilesRead)
	if m == nil {
		return nil
	}
	p := c.QueryParam("path")
	content, err := m.ReadText(p)
	if err != nil {
		return fileError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"path": p, "content": content, "size": len(content),
	})
}

type writeFileRequest struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func (s *Server) writeFile(c echo.Context) error {
	m := s.fileManager(c, permFilesWrite)
	if m == nil {
		return nil
	}
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, files.MaxTextBytes+(64<<10))
	var req writeFileRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid atau file terlalu besar"})
	}
	if err := m.WriteText(req.Path, req.Content); err != nil {
		return fileError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "path": req.Path, "size": len(req.Content)})
}

type createFileRequest struct {
	Path  string `json:"path"`
	IsDir bool   `json:"is_dir"`
}

func (s *Server) createFile(c echo.Context) error {
	m := s.fileManager(c, permFilesWrite)
	if m == nil {
		return nil
	}
	var req createFileRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	if err := m.Create(req.Path, req.IsDir); err != nil {
		return fileError(c, err)
	}
	return c.JSON(http.StatusCreated, map[string]any{"status": "ok", "path": req.Path})
}

type renameFileRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func (s *Server) renameFile(c echo.Context) error {
	m := s.fileManager(c, permFilesWrite)
	if m == nil {
		return nil
	}
	var req renameFileRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	if err := m.Rename(req.From, req.To); err != nil {
		return fileError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "path": req.To})
}

func (s *Server) deleteFile(c echo.Context) error {
	m := s.fileManager(c, permFilesWrite)
	if m == nil {
		return nil
	}
	if err := m.Remove(c.QueryParam("path")); err != nil {
		return fileError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) uploadFiles(c echo.Context) error {
	m := s.fileManager(c, permFilesWrite)
	if m == nil {
		return nil
	}
	dir := c.QueryParam("path")
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body,
		files.MaxUploadBytes+(1<<20))
	reader, err := c.Request().MultipartReader()
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "upload harus multipart form"})
	}
	type uploaded struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	var results []uploaded
	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		name := filepath.Base(strings.ReplaceAll(part.FileName(), "\\", "/"))
		if part.FormName() != "file" || name == "" || name == "." {
			part.Close()
			continue
		}
		size, err := m.Upload(dir, name, part)
		part.Close()
		if err != nil {
			return fileError(c, err)
		}
		results = append(results, uploaded{Name: name, Size: size})
	}
	if len(results) == 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "tidak ada file yang diupload"})
	}
	return c.JSON(http.StatusCreated, map[string]any{"files": results})
}

func (s *Server) downloadFile(c echo.Context) error {
	m := s.fileManager(c, permFilesRead)
	if m == nil {
		return nil
	}
	f, entry, err := m.OpenDownload(c.QueryParam("path"))
	if err != nil {
		return fileError(c, err)
	}
	defer f.Close()
	contentType := mime.TypeByExtension(filepath.Ext(entry.Name))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	header := c.Response().Header()
	header.Set(echo.HeaderContentType, contentType)
	header.Set(echo.HeaderContentDisposition,
		fmt.Sprintf("attachment; filename=%s", strconv.Quote(entry.Name)))
	http.ServeContent(c.Response(), c.Request(), entry.Name,
		entry.ModTime.Truncate(time.Second), f)
	return nil
}

type extractFileRequest struct {
	Path        string `json:"path"`
	Destination string `json:"destination"`
}

func (s *Server) extractFile(c echo.Context) error {
	m := s.fileManager(c, permFilesWrite)
	if m == nil {
		return nil
	}
	var req extractFileRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	result, err := m.Extract(req.Path, req.Destination)
	if err != nil {
		return fileError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "result": result})
}

type compressFileRequest struct {
	Path  string   `json:"path"`
	Paths []string `json:"paths"`
}

func (s *Server) compressFile(c echo.Context) error {
	m := s.fileManager(c, permFilesWrite)
	if m == nil {
		return nil
	}
	var req compressFileRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	var result files.CompressResult
	var err error
	if len(req.Paths) > 0 {
		result, err = m.CompressMany(req.Paths)
	} else {
		result, err = m.Compress(req.Path)
	}
	if err != nil {
		return fileError(c, err)
	}
	return c.JSON(http.StatusCreated, map[string]any{"status": "ok", "result": result})
}

type moveFilesRequest struct {
	Paths       []string `json:"paths"`
	Directory   string   `json:"directory"`
	Destination string   `json:"destination"`
}

func (s *Server) moveFiles(c echo.Context) error {
	m := s.fileManager(c, permFilesWrite)
	if m == nil {
		return nil
	}
	var req moveFilesRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	result, err := m.MoveMany(req.Paths, req.Directory, req.Destination)
	if err != nil {
		return fileError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "result": result})
}

type deleteFilesRequest struct {
	Paths []string `json:"paths"`
}

func (s *Server) deleteFiles(c echo.Context) error {
	m := s.fileManager(c, permFilesWrite)
	if m == nil {
		return nil
	}
	var req deleteFilesRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	deleted, err := m.RemoveMany(req.Paths)
	if err != nil {
		return fileError(c, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"status": "ok", "deleted": deleted})
}
