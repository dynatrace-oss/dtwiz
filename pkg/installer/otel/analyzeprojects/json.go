package analyzeprojects

import (
	"encoding/json"
	"io"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel"
)

type jsonInventory struct {
	Roots    []string      `json:"roots"`
	Runtimes []jsonRuntime `json:"runtimes"`
	Projects []jsonProject `json:"projects"`
}

type jsonRuntime struct {
	ID        string `json:"id"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// jsonProject carries the path and runtime that `dtwiz install otel --project
// <path> --runtime <runtime>` accepts unchanged. No ready-made command line is
// included: quoting a path safely depends on the caller's shell.
type jsonProject struct {
	Runtime string   `json:"runtime"`
	Path    string   `json:"path"`
	Markers []string `json:"markers"`
	PIDs    []int    `json:"pids,omitempty"`
	Module  string   `json:"module,omitempty"`
	Status  string   `json:"status"`
}

var statusNames = map[otel.ProjectStatus]string{
	otel.Instrumentable:     "instrumentable",
	otel.ManualSteps:        "manual_steps",
	otel.RuntimeUnavailable: "runtime_unavailable",
}

// RenderJSON writes inv to w as a single indented JSON document.
func RenderJSON(w io.Writer, inv otel.ProjectInventory) error {
	doc := jsonInventory{
		Roots:    append([]string{}, inv.Roots...),
		Runtimes: make([]jsonRuntime, 0, len(inv.Runtimes)),
		Projects: make([]jsonProject, 0, len(inv.Projects)),
	}
	for _, runtimeStatus := range inv.Runtimes {
		doc.Runtimes = append(doc.Runtimes, jsonRuntime{
			ID:        string(runtimeStatus.ID),
			Available: runtimeStatus.Available,
			Reason:    runtimeStatus.Reason,
		})
	}
	for _, project := range inv.Projects {
		doc.Projects = append(doc.Projects, jsonProject{
			Runtime: string(project.Runtime),
			Path:    project.Path,
			Markers: append([]string{}, project.Markers...),
			PIDs:    project.PIDs,
			Module:  project.Module,
			Status:  statusNames[project.Status],
		})
	}

	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(doc)
}
