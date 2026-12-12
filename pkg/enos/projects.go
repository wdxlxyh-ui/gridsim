package enos

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Connection holds the OU connection of one EnOS project. SecretKey is never returned by the API.
type Connection struct {
	ApigwAddress string `json:"apigw_address"` // host only, e.g. ag-cn5.envisioniot.com
	OrgID        string `json:"org_id"`        // OU / orgId
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
}

// Point is one measurement of an EnOS project: asset ID plus point ID, with a display name and unit.
type Point struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	AssetID string `json:"asset_id"`
	PointID string `json:"point_id"`
	Unit    string `json:"unit"`
}

// Project is one EnOS project card: a connection and its point list.
type Project struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Connection Connection `json:"connection"`
	Points     []Point    `json:"points"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// ProjectInput is the editable part of a project. On update, an empty SecretKey keeps the stored one.
type ProjectInput struct {
	Name       string     `json:"name"`
	Connection Connection `json:"connection"`
	Points     []Point    `json:"points"`
}

// Limits for user input.
const (
	MaxProjects       = 100
	MaxPointsPerProj  = 500
	maxNameLen        = 64
	legacyProjectName = "默认项目"
)

// ErrNotFound is returned when a project does not exist.
var ErrNotFound = errors.New("project not found")

// ValidationError reports input the user must fix. The message is shown to the user.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, args ...interface{}) error {
	return &ValidationError{Msg: fmt.Sprintf(format, args...)}
}

var hostPattern = regexp.MustCompile(`^[A-Za-z0-9.\-]+(:[0-9]{1,5})?$`)

// ProjectStore keeps all projects in one JSON file (config/enos/projects.json, mode 0600).
type ProjectStore struct {
	path     string
	mu       sync.RWMutex
	projects []Project
}

// OpenProjectStore loads projects from dir/projects.json. When that file does not exist
// yet, it migrates the legacy connection.json and replay.json in the same directory into
// one project. The legacy files are left in place.
func OpenProjectStore(dir string) (*ProjectStore, error) {
	s := &ProjectStore{path: filepath.Join(dir, "projects.json")}
	data, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &s.projects); err != nil {
			return nil, fmt.Errorf("parse %s: %w", s.path, err)
		}
	case os.IsNotExist(err):
		if migrated, ok := migrateLegacy(dir); ok {
			s.projects = []Project{migrated}
			if err := s.saveLocked(); err != nil {
				return nil, fmt.Errorf("save migrated projects: %w", err)
			}
			slog.Info("EnOS: migrated legacy connection.json and replay.json into project", "project", migrated.Name, "points", len(migrated.Points))
		}
	default:
		return nil, fmt.Errorf("read %s: %w", s.path, err)
	}
	return s, nil
}

// migrateLegacy turns the old single-connection files into one project.
func migrateLegacy(dir string) (Project, bool) {
	conn, err := LoadConnectionConfig(filepath.Join(dir, "connection.json"))
	if err != nil {
		return Project{}, false
	}
	p := Project{
		ID:   "default",
		Name: legacyProjectName,
		Connection: Connection{
			ApigwAddress: conn.ApigwAddress,
			OrgID:        conn.OrgID,
			AccessKey:    conn.AccessKey,
			SecretKey:    conn.SecretKey,
		},
		UpdatedAt: time.Now(),
	}
	if conn.Code != "" {
		p.Name = conn.Code
	}
	if data, err := os.ReadFile(filepath.Join(dir, "replay.json")); err == nil {
		var replay struct {
			Subscriptions []struct {
				AssetID  string   `json:"asset_id"`
				PointIDs []string `json:"point_ids"`
			} `json:"subscriptions"`
		}
		if json.Unmarshal(data, &replay) == nil {
			for _, sub := range replay.Subscriptions {
				for _, pid := range sub.PointIDs {
					p.Points = append(p.Points, Point{
						ID:      newID("pt"),
						Name:    pid,
						AssetID: sub.AssetID,
						PointID: pid,
					})
				}
			}
		}
	}
	return p, true
}

// List returns copies of all projects in creation order.
func (s *ProjectStore) List() []Project {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Project, len(s.projects))
	for i, p := range s.projects {
		out[i] = cloneProject(p)
	}
	return out
}

// Get returns a copy of one project.
func (s *ProjectStore) Get(id string) (Project, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.projects {
		if p.ID == id {
			return cloneProject(p), true
		}
	}
	return Project{}, false
}

// Create adds a project. The access key and secret key are required.
func (s *ProjectStore) Create(in ProjectInput) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.projects) >= MaxProjects {
		return Project{}, invalid("项目数量已达上限 %d", MaxProjects)
	}
	p := Project{
		ID:         newID("prj"),
		Name:       strings.TrimSpace(in.Name),
		Connection: normalizeConnection(in.Connection),
		Points:     in.Points,
		UpdatedAt:  time.Now(),
	}
	if err := validateProject(&p, true); err != nil {
		return Project{}, err
	}
	s.projects = append(s.projects, p)
	if err := s.saveLocked(); err != nil {
		s.projects = s.projects[:len(s.projects)-1]
		return Project{}, err
	}
	return cloneProject(p), nil
}

// Update replaces the name, connection and points of a project. An empty SecretKey keeps the stored key.
func (s *ProjectStore) Update(id string, in ProjectInput) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.projects {
		if s.projects[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Project{}, ErrNotFound
	}
	old := s.projects[idx]
	next := Project{
		ID:         old.ID,
		Name:       strings.TrimSpace(in.Name),
		Connection: normalizeConnection(in.Connection),
		Points:     in.Points,
		UpdatedAt:  time.Now(),
	}
	if next.Connection.SecretKey == "" {
		next.Connection.SecretKey = old.Connection.SecretKey
	}
	if err := validateProject(&next, false); err != nil {
		return Project{}, err
	}
	s.projects[idx] = next
	if err := s.saveLocked(); err != nil {
		s.projects[idx] = old
		return Project{}, err
	}
	return cloneProject(next), nil
}

// Delete removes a project. Strategies that still reference it stop producing values.
func (s *ProjectStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.projects {
		if s.projects[i].ID == id {
			next := make([]Project, 0, len(s.projects)-1)
			next = append(next, s.projects[:i]...)
			next = append(next, s.projects[i+1:]...)
			prev := s.projects
			s.projects = next
			if err := s.saveLocked(); err != nil {
				s.projects = prev
				return err
			}
			return nil
		}
	}
	return ErrNotFound
}

// FindPoint returns the project and point whose asset ID and point ID match.
func (s *ProjectStore) FindPoint(assetID, pointID string) (projectID, pointRef string, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.projects {
		for _, pt := range p.Points {
			if pt.AssetID == assetID && pt.PointID == pointID {
				return p.ID, pt.ID, true
			}
		}
	}
	return "", "", false
}

// saveLocked writes the file atomically with mode 0600. The caller holds s.mu.
func (s *ProjectStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := json.MarshalIndent(s.projects, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal projects: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return fmt.Errorf("write projects: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("replace projects file: %w", err)
	}
	return nil
}

func normalizeConnection(c Connection) Connection {
	c.ApigwAddress = strings.TrimSpace(c.ApigwAddress)
	c.ApigwAddress = strings.TrimPrefix(c.ApigwAddress, "https://")
	c.ApigwAddress = strings.TrimPrefix(c.ApigwAddress, "http://")
	c.ApigwAddress = strings.TrimRight(c.ApigwAddress, "/")
	c.OrgID = strings.TrimSpace(c.OrgID)
	c.AccessKey = strings.TrimSpace(c.AccessKey)
	c.SecretKey = strings.TrimSpace(c.SecretKey)
	return c
}

// validateProject checks a project and normalizes its points. requireSecret is true on create.
func validateProject(p *Project, requireSecret bool) error {
	if p.Name == "" {
		return invalid("项目名称不能为空")
	}
	if len([]rune(p.Name)) > maxNameLen {
		return invalid("项目名称不能超过 %d 个字符", maxNameLen)
	}
	c := p.Connection
	if c.ApigwAddress == "" {
		return invalid("API 地址不能为空")
	}
	if !hostPattern.MatchString(c.ApigwAddress) {
		return invalid("API 地址只能填写主机名，例如 ag-cn5.envisioniot.com")
	}
	if c.OrgID == "" {
		return invalid("OU / orgId 不能为空")
	}
	if c.AccessKey == "" {
		return invalid("Access Key 不能为空")
	}
	if c.SecretKey == "" && requireSecret {
		return invalid("Secret Key 不能为空")
	}
	if len(p.Points) > MaxPointsPerProj {
		return invalid("每个项目最多 %d 个测点", MaxPointsPerProj)
	}

	seenID := make(map[string]bool)
	seenRef := make(map[string]bool)
	for i := range p.Points {
		pt := &p.Points[i]
		pt.AssetID = strings.TrimSpace(pt.AssetID)
		pt.PointID = strings.TrimSpace(pt.PointID)
		pt.Name = strings.TrimSpace(pt.Name)
		pt.Unit = strings.TrimSpace(pt.Unit)
		if pt.AssetID == "" || pt.PointID == "" {
			return invalid("第 %d 个测点的资产 ID 和测点 ID 不能为空", i+1)
		}
		if pt.Name == "" {
			pt.Name = pt.PointID
		}
		if pt.ID == "" {
			pt.ID = newID("pt")
		}
		if seenID[pt.ID] {
			return invalid("测点 ID 重复：%s", pt.ID)
		}
		seenID[pt.ID] = true
		ref := pt.AssetID + "\x00" + pt.PointID
		if seenRef[ref] {
			return invalid("测点重复：资产 %s 的测点 %s 已在列表中", pt.AssetID, pt.PointID)
		}
		seenRef[ref] = true
	}
	return nil
}

func cloneProject(p Project) Project {
	out := p
	out.Points = append([]Point(nil), p.Points...)
	return out
}

func newID(prefix string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(b)
}
