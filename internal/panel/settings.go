package panel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const defaultLanguage = "en"

type settingsFile struct {
	Language   string `json:"language"`
	AccessPath string `json:"access_path,omitempty"`
}

type settingsContextKey struct{}

var accessPathPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

func requestSettings(r *http.Request) settingsFile {
	settings, _ := r.Context().Value(settingsContextKey{}).(settingsFile)
	return settings
}

func accessPrefix(accessPath string) string {
	if accessPath == "" {
		return ""
	}
	return "/" + accessPath
}

func panelURLPath(r *http.Request, route string) string {
	return accessPrefix(requestSettings(r).AccessPath) + route
}

// panelSettings belongs to the single administrator and applies to the whole UI,
// including login. It is independent of TrustTunnel's applied and draft state.
type panelSettings struct {
	mu    sync.RWMutex
	path  string
	value settingsFile
}

func validLanguage(language string) bool {
	return language == "en" || language == "ru"
}

func newPanelSettings(stateDir string) (*panelSettings, error) {
	s := &panelSettings{
		path:  filepath.Join(stateDir, "settings.json"),
		value: settingsFile{Language: defaultLanguage},
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		// Older installations have no preferences file. Use English without
		// rewriting their authentication state or creating a file until a save.
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read panel settings: %w", err)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var saved settingsFile
	if err := decoder.Decode(&saved); err != nil {
		return nil, fmt.Errorf("invalid panel settings: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF || !validLanguage(saved.Language) {
		return nil, errors.New("invalid panel settings: expected a single object with language en or ru")
	}
	if saved.AccessPath != "" && !accessPathPattern.MatchString(saved.AccessPath) {
		return nil, errors.New("invalid panel settings: invalid access_path")
	}
	s.value = saved
	return s, nil
}

func (s *panelSettings) snapshot() settingsFile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.value
}

func (s *panelSettings) setLanguage(language string) error {
	if !validLanguage(language) {
		return uiError("error.language_invalid")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	value := s.value
	value.Language = language
	return s.persist(value)
}

func (s *panelSettings) setAccessPath(previous, next string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.value.AccessPath != previous {
		return uiError("error.access_path_changed")
	}
	value := s.value
	value.AccessPath = next
	return s.persist(value)
}

// persist requires the write lock. Keep serving the current settings until the
// new settings are on disk, so the administrator can retry a failed save.
func (s *panelSettings) persist(value settingsFile) error {
	if err := atomicJSON(s.path, value); err != nil {
		return uiError("error.settings_save")
	}
	s.value = value
	return nil
}

func (s *Server) preferences(w http.ResponseWriter, r *http.Request, _ session) {
	language := r.PostForm.Get("language")
	if !validLanguage(language) {
		s.audit("settings/preferences", s.remoteIP(r), false)
		http.Error(w, translate(requestLanguage(r), "error.language_invalid"), http.StatusBadRequest)
		return
	}
	if err := s.settings.setLanguage(language); err != nil {
		s.audit("settings/preferences", s.remoteIP(r), false)
		http.Error(w, errorText(requestLanguage(r), err), http.StatusInternalServerError)
		return
	}

	s.audit("settings/preferences", s.remoteIP(r), true)
	http.Redirect(w, r, panelURLPath(r, "/settings?notice=preferences"), http.StatusSeeOther)
}

func (s *Server) saveAccessPath(w http.ResponseWriter, r *http.Request, _ session) {
	const action = "settings/access-path"
	accessPath := strings.TrimPrefix(strings.TrimSpace(r.PostForm.Get("access_path")), "/")
	if !accessPathPattern.MatchString(accessPath) {
		s.audit(action, s.remoteIP(r), false)
		http.Error(w, translate(requestLanguage(r), "error.access_path_invalid"), http.StatusBadRequest)
		return
	}
	if err := s.settings.setAccessPath(requestSettings(r).AccessPath, accessPath); err != nil {
		s.audit(action, s.remoteIP(r), false)
		status := http.StatusInternalServerError
		if err == uiError("error.access_path_changed") {
			status = http.StatusConflict
		}
		http.Error(w, errorText(requestLanguage(r), err), status)
		return
	}

	s.audit(action, s.remoteIP(r), true)
	http.Redirect(w, r, accessPrefix(accessPath)+"/settings?notice=access-path", http.StatusSeeOther)
}
