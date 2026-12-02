package tui

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/d0mkaaa/gopull/internal/store"
)

func (m Model) updateImportOverlay(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.overlay = overlayNone
		m.importInput.Blur()
		m.importInput.SetValue("")
		return m, nil
	case tea.KeyEnter:
		path := strings.TrimSpace(m.importInput.Value())
		if path == "" {
			return m, nil
		}
		m.overlay = overlayNone
		m.importInput.Blur()
		m.importInput.SetValue("")
		return m, importFileCmd(m.store, path)
	}
	var cmd tea.Cmd
	m.importInput, cmd = m.importInput.Update(msg)
	return m, cmd
}

func (m Model) doSave() (tea.Model, tea.Cmd) {
	m.status = ""
	req := m.editor.BuildRequest()
	if req.Name == "" {
		if req.URL != "" {
			if u, err := url.Parse(req.URL); err == nil && u.Path != "" && u.Path != "/" {
				req.Name = req.Method + " " + u.Path
			} else {
				raw := req.URL
				if len(raw) > 50 {
					raw = raw[:50]
				}
				req.Name = raw
			}
		} else {
			req.Name = req.Method + " request"
		}
	}

	collID := m.editor.collectionID
	st := m.store

	return m, func() tea.Msg {
		if collID == "" {
			c, err := st.EnsureDefaultCollection()
			if err != nil {
				return errMsg{err}
			}
			collID = c.ID
		}
		if err := st.SaveRequest(collID, &req); err != nil {
			return errMsg{err}
		}
		cols, err := st.LoadCollections()
		if err != nil {
			return errMsg{err}
		}
		return collectionsUpdatedMsg{cols: cols, status: "saved"}
	}
}

func importFileCmd(st *store.Store, path string) tea.Cmd {
	return func() tea.Msg {
		col, err := importCollection(st, path)
		if err != nil {
			return importDoneMsg{err: err}
		}
		cols, err := st.LoadCollections()
		return importDoneMsg{col: col, cols: cols, err: err}
	}
}

func importCollection(st *store.Store, path string) (*store.Collection, error) {
	col, err := parseImport(path)
	if err != nil {
		return nil, err
	}
	if col == nil {
		return nil, fmt.Errorf("no requests found in %s", path)
	}
	if err := st.SaveCollection(col); err != nil {
		return nil, fmt.Errorf("save: %w", err)
	}
	return col, nil
}

func parseImport(path string) (*store.Collection, error) {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return store.FetchAndImportOpenAPI(path)
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return store.LoadPlainCollection(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	base := filepath.Base(path)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	ext := strings.ToLower(filepath.Ext(path))
	var col *store.Collection
	switch {
	case ext == ".http" || ext == ".rest" || store.LooksLikeHTTPFile(data):
		col, err = store.ImportHTTPFile(data)
	case store.LooksLikeOpenAPI(data):
		col, err = store.ImportOpenAPI(data)
	default:
		return store.ImportPostman(data)
	}
	if err == nil && col != nil {
		col.Name = name
	}
	return col, err
}

func (m Model) onImportDone(msg importDoneMsg) (tea.Model, tea.Cmd) {
	if msg.cols != nil {
		m.sidebar = m.sidebar.Refresh(msg.cols)
	}
	if msg.col == nil {
		return m.withStatus("import failed: " + msg.err.Error())
	}
	return m.withStatus("imported: " + msg.col.Name)
}

type collectionExport struct {
	ext   string
	write func(c *store.Collection, path string) error
}

var (
	postmanExport = collectionExport{ext: ".json", write: func(c *store.Collection, path string) error {
		data, err := store.ExportPostman(c)
		if err != nil {
			return err
		}
		return os.WriteFile(path, data, 0o644)
	}}
	httpFileExport = collectionExport{ext: ".http", write: func(c *store.Collection, path string) error {
		data, err := store.ExportHTTPFile(c)
		if err != nil {
			return err
		}
		return os.WriteFile(path, data, 0o644)
	}}
	plainExport = collectionExport{ext: ".gopull.d", write: store.ExportPlainCollection}
)

func (m Model) exportCollection(format collectionExport) (tea.Model, tea.Cmd) {
	collID := m.sidebar.activeCollID
	if collID == "" {
		return m.withStatus("no collection open to export")
	}
	m.status = ""
	st := m.store
	return m, func() tea.Msg {
		cols, err := st.LoadCollections()
		if err != nil {
			return exportDoneMsg{err: err}
		}
		for _, c := range cols {
			if c.ID != collID {
				continue
			}
			name := sanitizeFilename(c.Name) + format.ext
			if err := format.write(c, name); err != nil {
				return exportDoneMsg{err: err}
			}
			abs, _ := filepath.Abs(name)
			return exportDoneMsg{path: abs}
		}
		return exportDoneMsg{err: fmt.Errorf("collection not found")}
	}
}

func mutateCollectionsCmd(st *store.Store, status string, mutate func() error) tea.Cmd {
	return func() tea.Msg {
		if err := mutate(); err != nil {
			return errMsg{err}
		}
		cols, err := st.LoadCollections()
		if err != nil {
			return errMsg{err}
		}
		return collectionsUpdatedMsg{cols: cols, status: status}
	}
}

func deleteRequestCmd(st *store.Store, collID, reqID string) tea.Cmd {
	return mutateCollectionsCmd(st, "deleted", func() error { return st.DeleteRequest(collID, reqID) })
}

func deleteCollectionCmd(st *store.Store, collID string) tea.Cmd {
	return mutateCollectionsCmd(st, "collection deleted", func() error { return st.DeleteCollection(collID) })
}

func renameCollectionCmd(st *store.Store, collID, name string) tea.Cmd {
	return mutateCollectionsCmd(st, "renamed", func() error { return st.RenameCollection(collID, name) })
}

func renameRequestCmd(st *store.Store, collID, reqID, name string) tea.Cmd {
	return mutateCollectionsCmd(st, "renamed", func() error { return st.RenameRequest(collID, reqID, name) })
}

func duplicateRequestCmd(st *store.Store, collID, reqID string) tea.Cmd {
	return mutateCollectionsCmd(st, "duplicated", func() error {
		_, err := st.DuplicateRequest(collID, reqID)
		return err
	})
}

func moveRequestCmd(st *store.Store, collID, reqID string, delta int) tea.Cmd {
	return mutateCollectionsCmd(st, "", func() error { return st.MoveRequest(collID, reqID, delta) })
}

func saveBodyCmd(body, contentType string) tea.Cmd {
	return func() tea.Msg {
		ext := extForContentType(contentType)
		name := fmt.Sprintf("response_%s%s", time.Now().Format("20060102_150405"), ext)
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			return fileWrittenMsg{err: err}
		}
		abs, _ := filepath.Abs(name)
		return fileWrittenMsg{path: abs}
	}
}

func extForContentType(ct string) string {
	ct = strings.ToLower(ct)
	switch {
	case strings.Contains(ct, "json"):
		return ".json"
	case strings.Contains(ct, "html"):
		return ".html"
	case strings.Contains(ct, "xml"):
		return ".xml"
	case strings.Contains(ct, "javascript"):
		return ".js"
	case strings.Contains(ct, "css"):
		return ".css"
	case strings.Contains(ct, "yaml"):
		return ".yaml"
	default:
		return ".txt"
	}
}
