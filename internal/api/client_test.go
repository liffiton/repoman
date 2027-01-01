package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGetCourses(t *testing.T) {
	const body = `[
		{"id": "cs101", "name": "Intro to CS", "archived": false, "archived_at": null},
		{"id": "cs102", "name": "Algorithms", "archived": true, "archived_at": "2026-01-05T12:30:00Z"}
	]`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/courses" {
			t.Errorf("expected path /api/v1/courses, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "test-key")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	courses, err := client.GetCourses()
	if err != nil {
		t.Fatalf("GetCourses failed: %v", err)
	}
	if len(courses) != 2 {
		t.Fatalf("expected 2 courses, got %d: %+v", len(courses), courses)
	}

	if courses[0].ID != "cs101" || courses[0].Name != "Intro to CS" {
		t.Errorf("unexpected first course: %+v", courses[0])
	}
	if courses[0].Archived || courses[0].ArchivedAt != nil {
		t.Errorf("expected first course to be active, got %+v", courses[0])
	}

	if !courses[1].Archived || courses[1].ArchivedAt == nil {
		t.Fatalf("expected second course to be archived with a timestamp, got %+v", courses[1])
	}
	want := time.Date(2026, 1, 5, 12, 30, 0, 0, time.UTC)
	if !courses[1].ArchivedAt.Equal(want) {
		t.Errorf("expected archived_at %s, got %s", want, *courses[1].ArchivedAt)
	}
}

func TestGetAssignments(t *testing.T) {
	expectedAssignments := []Assignment{
		{ID: "lab1", Name: "Lab 1"},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/courses/cs101/assignments" {
			t.Errorf("expected path /api/v1/courses/cs101/assignments, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(expectedAssignments)
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "test-key")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	assignments, err := client.GetAssignments("cs101")
	if err != nil {
		t.Fatalf("GetAssignments failed: %v", err)
	}
	if len(assignments) != 1 || assignments[0].ID != "lab1" {
		t.Errorf("unexpected assignments: %+v", assignments)
	}
}

func TestGetAssignmentRepos(t *testing.T) {
	expectedRepos := []Repo{
		{Name: "named-repo", URL: "https://github.com/user/named-repo"},
		{Name: "", URL: "https://github.com/user/unnamed-repo"},
		{Name: "unknown", URL: "git@github.com:user/unknown-repo.git"},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/assignments/lab1/repos" {
			t.Errorf("expected path /api/v1/assignments/lab1/repos, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(expectedRepos)
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "test-key")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	repos, err := client.GetAssignmentRepos("lab1")
	if err != nil {
		t.Fatalf("GetAssignmentRepos failed: %v", err)
	}

	if len(repos) != 3 {
		t.Fatalf("expected 3 repos, got %d", len(repos))
	}

	if repos[0].Name != "named-repo" {
		t.Errorf("expected named-repo, got %s", repos[0].Name)
	}
	if repos[1].Name != "unnamed-repo" {
		t.Errorf("expected unnamed-repo, got %s", repos[1].Name)
	}
	if repos[2].Name != "unknown-repo" {
		t.Errorf("expected unknown-repo, got %s", repos[2].Name)
	}
}

func TestErrorJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error": "Not Found", "message": "Course not found"}`))
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "test-key")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	_, err = client.GetCourses()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "404") || !strings.Contains(err.Error(), "Course not found") {
		t.Errorf("expected error to mention status and message, got: %v", err)
	}
}

func TestErrorNonJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`internal server error`))
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "test-key")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	_, err = client.GetCourses()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "500") || !strings.Contains(err.Error(), "internal server error") {
		t.Errorf("expected error to mention status and raw body, got: %v", err)
	}
}

func TestExtractRepoName(t *testing.T) {
	tests := []struct {
		url  string
		want string
	}{
		{"https://github.com/user/repo", "repo"},
		{"https://github.com/user/repo.git", "repo"},
		{"git@github.com:user/repo.git", "repo"},
		{"git@github.com:repo.git", "repo"},
		{"ssh://git@github.com/user/repo.git", "repo"},
		{"https://github.com/user/repo/", "repo"},
	}

	for _, tt := range tests {
		if got := extractRepoName(tt.url); got != tt.want {
			t.Errorf("extractRepoName(%q) = %q, want %q", tt.url, got, tt.want)
		}
	}
}

func TestIDEscaping(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "test-key")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	if _, err := client.GetAssignments("../a?b"); err != nil {
		t.Fatalf("GetAssignments failed: %v", err)
	}
	if want := "/api/v1/courses/..%2Fa%3Fb/assignments"; gotPath != want {
		t.Errorf("expected path %s, got %s", want, gotPath)
	}

	if _, err := client.GetAssignmentRepos("../a?b"); err != nil {
		t.Fatalf("GetAssignmentRepos failed: %v", err)
	}
	if want := "/api/v1/assignments/..%2Fa%3Fb/repos"; gotPath != want {
		t.Errorf("expected path %s, got %s", want, gotPath)
	}
}

func TestRepoWebURLs(t *testing.T) {
	tests := []struct {
		url         string
		branch      string
		wantWeb     string
		wantCompare string
	}{
		{"https://github.com/org/lab1.git", "main", "https://github.com/org/lab1", "https://github.com/org/lab1/compare/abc...main"},
		{"https://user:secret@github.com/org/lab1/", "fix/a#1", "https://github.com/org/lab1", "https://github.com/org/lab1/compare/abc...fix/a%231"},
		{"git@github.com:org/lab1.git", "main", "", ""},
		{"file:///tmp/lab1", "main", "", ""},
		{"https://github.com/org/\x1b]8;;lab1", "main", "", ""},
		{"", "main", "", ""},
	}
	for _, tt := range tests {
		r := Repo{URL: tt.url}
		if got := r.WebURL(); got != tt.wantWeb {
			t.Errorf("WebURL() for %q = %q, want %q", tt.url, got, tt.wantWeb)
		}
		if got := r.CompareURL("abc", tt.branch); got != tt.wantCompare {
			t.Errorf("CompareURL() for %q = %q, want %q", tt.url, got, tt.wantCompare)
		}
	}
}
