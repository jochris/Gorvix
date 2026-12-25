// Package docker defines the runtime abstraction for running servers.
//
// Tahap 1 only defines the interface and stubs: both the "docker" mode
// (containers) and the "process" mode (plain OS processes, for hosts without
// Docker) return ErrNotImplemented. Real implementations land in tahap 2.
package docker

import (
	"context"
	"errors"
	"fmt"
)

// ErrNotImplemented is returned by the tahap 1 runtime stubs.
var ErrNotImplemented = errors.New("runtime: not implemented (tahap 2)")

// Mode selects how a server is run.
type Mode string

const (
	ModeDocker  Mode = "docker"
	ModeProcess Mode = "process"
)

// Spec describes a server instance to run.
type Spec struct {
	ID      string
	Name    string
	Image   string // egg name / docker image, depending on mode
	Workdir string
	Command []string
	Env     map[string]string
}

// Status reports the state of a server instance.
type Status struct {
	ID    string `json:"id"`
	Mode  Mode   `json:"mode"`
	State string `json:"state"` // e.g. "running", "stopped"
}

// Runtime abstracts running a server, via Docker or a plain process.
type Runtime interface {
	Mode() Mode
	Create(ctx context.Context, spec Spec) error
	Start(ctx context.Context, id string) error
	Stop(ctx context.Context, id string) error
	Remove(ctx context.Context, id string) error
	Status(ctx context.Context, id string) (Status, error)
}

// New returns the runtime for mode. Tahap 1: stubs only.
func New(mode Mode) (Runtime, error) {
	switch mode {
	case ModeDocker:
		return DockerRuntime{}, nil
	case ModeProcess:
		return ProcessRuntime{}, nil
	default:
		return nil, fmt.Errorf("runtime: unknown mode %q", mode)
	}
}

// DockerRuntime runs servers as Docker containers (tahap 2).
type DockerRuntime struct{}

func (DockerRuntime) Mode() Mode                           { return ModeDocker }
func (DockerRuntime) Create(context.Context, Spec) error   { return ErrNotImplemented }
func (DockerRuntime) Start(context.Context, string) error  { return ErrNotImplemented }
func (DockerRuntime) Stop(context.Context, string) error   { return ErrNotImplemented }
func (DockerRuntime) Remove(context.Context, string) error { return ErrNotImplemented }
func (DockerRuntime) Status(context.Context, string) (Status, error) {
	return Status{}, ErrNotImplemented
}

// ProcessRuntime runs servers as plain OS processes (tahap 2).
type ProcessRuntime struct{}

func (ProcessRuntime) Mode() Mode                           { return ModeProcess }
func (ProcessRuntime) Create(context.Context, Spec) error   { return ErrNotImplemented }
func (ProcessRuntime) Start(context.Context, string) error  { return ErrNotImplemented }
func (ProcessRuntime) Stop(context.Context, string) error   { return ErrNotImplemented }
func (ProcessRuntime) Remove(context.Context, string) error { return ErrNotImplemented }
func (ProcessRuntime) Status(context.Context, string) (Status, error) {
	return Status{}, ErrNotImplemented
}
