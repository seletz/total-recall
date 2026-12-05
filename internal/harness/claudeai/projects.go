package claudeai

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Projects (#501). The export does not say which chat belongs to which
// claude.ai project: conversations.json has no reference in the exports
// seen so far, projects.json lists the projects (UUID, name) only. Where a
// chat does carry one (project_uuid, or project with uuid and name) the
// adapter uses it. Beyond that a mapping the user writes assigns folders:
// a JSON object whose keys are chat UUIDs, claude.ai project UUIDs or
// project names and whose values are folders. The working directory of a
// chat is the folder of its UUID, else of its project's UUID, else of its
// project's name; a chat of a claude.ai project without folder gets the
// path ProjectRoot/<name>, which is no directory but lets [[project]]
// assign it; a chat without either counts under ProjectRoot itself, so
// every chat has a project key (#502). The chats the mapping gives a
// folder are remembered (Assigned): ingest keeps a stored cwd, the import
// sets theirs explicitly afterwards.

// ProjectRoot is the path prefix of a claude.ai project without folder.
const ProjectRoot = "/claude.ai"

// projectsFile is the file of the export with the claude.ai projects.
const projectsFile = "projects.json"

// WithProjectFolders sets the folders of chats and claude.ai projects (see
// LoadProjectFolders); the folders are absolute.
func WithProjectFolders(m map[string]string) Option {
	return func(a *Adapter) { a.folders = m }
}

// LoadProjectFolders reads a mapping file: a JSON object from chat UUID,
// claude.ai project UUID or project name to a folder, absolute or with
// "~/" for home. It returns the folders cleaned and absolute.
func LoadProjectFolders(path, home string) (map[string]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw map[string]string
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("%s: want a JSON object from chat UUID, project UUID or project name to a folder: %w", path, err)
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		f := v
		if f == "~" || strings.HasPrefix(f, "~/") {
			f = filepath.Join(home, strings.TrimPrefix(f, "~"))
		}
		if !filepath.IsAbs(f) {
			return nil, fmt.Errorf("%s: folder %q of %q is no absolute path", path, v, k)
		}
		out[k] = filepath.Clean(f)
	}
	return out, nil
}

// projectRef is the project reference a chat may carry.
type projectRef struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

// projectNames reads projects.json next to conversations.json of the
// export at path (in the ZIP or the directory): UUID to name. An export
// without it has no names.
func projectNames(path string) map[string]string {
	rc, err := openFile(path, projectsFile)
	if err != nil {
		return nil
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(rc)
	if err != nil {
		return nil
	}
	var ps []projectRef
	if json.Unmarshal(b, &ps) != nil {
		return nil
	}
	out := make(map[string]string, len(ps))
	for _, p := range ps {
		if p.UUID != "" {
			out[p.UUID] = p.Name
		}
	}
	return out
}

// cwd is the working directory of a chat: its folder from the mapping, or
// the path of its claude.ai project, or "".
func (a *Adapter) cwd(c conversation, names map[string]string) string {
	uuid, name := c.ProjectUUID, ""
	if c.Project != nil {
		uuid = firstNonEmpty(uuid, c.Project.UUID)
		name = c.Project.Name
	}
	if n := names[uuid]; n != "" {
		name = n
	}
	for _, k := range []string{c.UUID, uuid, name} {
		if f := a.folders[k]; k != "" && f != "" {
			a.mu.Lock()
			if a.assigned == nil {
				a.assigned = map[string]string{}
			}
			a.assigned[HarnessName+":"+c.UUID] = f
			a.mu.Unlock()
			return f
		}
	}
	if name == "" {
		return ProjectRoot
	}
	return ProjectRoot + "/" + strings.ReplaceAll(name, "/", "-")
}

// Mapped reports whether the adapter has a mapping (WithProjectFolders).
func (a *Adapter) Mapped() bool { return a.folders != nil }

// Assigned returns the sessions the mapping gave a folder in the exports
// read so far: session ID to folder.
func (a *Adapter) Assigned() map[string]string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make(map[string]string, len(a.assigned))
	for k, v := range a.assigned {
		out[k] = v
	}
	return out
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}
