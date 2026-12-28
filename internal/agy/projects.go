package agy

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/xinx1n/agys/internal/config"
)

// OutsideOfProjectID is the sentinel project_id used by Antigravity Desktop for unassigned chats.
const OutsideOfProjectID = "outside-of-project"

// DesktopProject represents an Antigravity Desktop project loaded from ~/.gemini/config/projects/*.json.
type DesktopProject struct {
	ID   string
	Name string
	Dirs []string // canonicalized local paths
	URIs []string // canonical file:// URIs
}

// HasExistingDir reports whether the project has no dirs or at least one existing directory on disk.
func (p DesktopProject) HasExistingDir() bool {
	if len(p.Dirs) == 0 {
		return true
	}
	for _, d := range p.Dirs {
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

type desktopProjectFile struct {
	ID               string                  `json:"id"`
	Name             string                  `json:"name"`
	ProjectResources desktopProjectResources `json:"projectResources"`
	PermissionGrants map[string]any          `json:"permissionGrants"`
	Settings         map[string]any          `json:"settings"`
	IsWorkspaceOnly  bool                    `json:"isWorkspaceOnly"`
	Sidecar          *struct {
		SidecarID string `json:"sidecarId"`
	} `json:"sidecar,omitempty"`
}

type desktopProjectResources struct {
	Resources []desktopProjectResource `json:"resources"`
}

type desktopProjectResource struct {
	FolderURI string `json:"folderUri,omitempty"`
	GitFolder *struct {
		FolderURI string `json:"folderUri,omitempty"`
	} `json:"gitFolder,omitempty"`
}

// DefaultProjectsDir resolves ~/.gemini/config/projects relative to appHome (~/.gemini/antigravity).
func DefaultProjectsDir(appHome string) string {
	trimmed := strings.TrimSpace(appHome)
	if trimmed == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(filepath.Clean(trimmed)), "config", "projects")
}

// LoadDesktopProjects reads user-facing Antigravity Desktop projects from projectsDir.
// Internal sidecar projects and default-cli-project.json are excluded.
func LoadDesktopProjects(projectsDir string) ([]DesktopProject, error) {
	if strings.TrimSpace(projectsDir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	var out []DesktopProject
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || e.Name() == "default-cli-project.json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(projectsDir, e.Name()))
		if err != nil {
			continue
		}
		var proj desktopProjectFile
		if err := json.Unmarshal(data, &proj); err != nil {
			continue
		}
		id := strings.TrimSpace(proj.ID)
		if id == "" {
			continue
		}
		if proj.Sidecar != nil && strings.TrimSpace(proj.Sidecar.SidecarID) != "" {
			continue
		}

		var dirs []string
		var uris []string
		seenDir := make(map[string]bool)
		for _, res := range proj.ProjectResources.Resources {
			rawURI := strings.TrimSpace(res.FolderURI)
			if rawURI == "" && res.GitFolder != nil {
				rawURI = strings.TrimSpace(res.GitFolder.FolderURI)
			}
			if rawURI == "" {
				continue
			}
			decoded := DecodeWorkspaceURI(rawURI)
			if decoded == "" {
				continue
			}
			canon := config.CanonicalCasePath(decoded)
			if seenDir[canon] {
				continue
			}
			seenDir[canon] = true
			dirs = append(dirs, canon)
			uris = append(uris, EncodeFileURI(canon))
		}

		name := strings.TrimSpace(proj.Name)
		if name == "" && len(dirs) > 0 {
			name = filepath.Base(dirs[0])
		}
		if name == "" {
			name = id
		}

		out = append(out, DesktopProject{
			ID:   id,
			Name: name,
			Dirs: dirs,
			URIs: uris,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// LoadDesktopProjectMap loads Desktop projects keyed by project ID.
func LoadDesktopProjectMap(projectsDir string) map[string]DesktopProject {
	list, err := LoadDesktopProjects(projectsDir)
	if err != nil || len(list) == 0 {
		return map[string]DesktopProject{}
	}
	m := make(map[string]DesktopProject, len(list))
	for _, p := range list {
		m[p.ID] = p
	}
	return m
}
