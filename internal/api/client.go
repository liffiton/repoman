// Package api provides a client for the Repoman web application.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Course represents a course in the web application.
type Course struct {
	ArchivedAt *time.Time `json:"archived_at"`
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Archived   bool       `json:"archived"`
}

// Assignment represents an assignment in a course.
type Assignment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Repo represents a git repository for an assignment.
type Repo struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// WebURL returns the address of the repository's web page, or "" if its clone URL is not
// a valid HTTP(S) URL.
func (r Repo) WebURL() string {
	u := r.parseWebURL()
	if u == nil {
		return ""
	}
	return u.String()
}

// CompareURL returns the address of the web page showing the changes on branch since the
// given commit, or "" if the repository has no web page.
func (r Repo) CompareURL(commit, branch string) string {
	u := r.parseWebURL()
	if u == nil {
		return ""
	}
	u.Path += "/compare/" + commit + "..." + branch // escaped as needed by String
	return u.String()
}

// parseWebURL derives the address of the repository's web page from its clone URL. It
// returns nil if the clone URL is not a valid HTTP(S) URL.
func (r Repo) parseWebURL() *url.URL {
	u, err := url.Parse(r.URL) // rejects control characters
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil
	}
	u.User = nil
	u.Path = strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), ".git")
	u.RawPath = ""
	return u
}

// Client is a client for the Repoman web application.
type Client struct {
	httpClient *http.Client
	baseURL    *url.URL
	apiKey     string
}

// NewClient creates a new API client.
func NewClient(baseURLStr, apiKey string) (*Client, error) {
	u, err := url.Parse(baseURLStr)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}

	return &Client{
		baseURL: u,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}, nil
}

func (c *Client) doRequest(method string, u *url.URL) (*http.Response, error) {
	req, err := http.NewRequest(method, u.String(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	if c.apiKey != "" {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.apiKey))
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	if resp.StatusCode == http.StatusUnauthorized {
		_ = resp.Body.Close()
		return nil, errors.New("unauthorized: invalid API key")
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		_ = resp.Body.Close()

		// The API returns structured JSON errors: {"error": "...", "message": "..."}.
		var apiErr struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &apiErr) == nil && apiErr.Message != "" {
			return nil, fmt.Errorf("unexpected status code %d: %s", resp.StatusCode, apiErr.Message)
		}

		// Fall back to a snippet of the raw body for non-JSON error responses
		errMsg := strings.TrimSpace(string(body))
		if errMsg != "" {
			return nil, fmt.Errorf("unexpected status code %d: %s", resp.StatusCode, errMsg)
		}
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	return resp, nil
}

// GetCourses fetches the list of courses.
func (c *Client) GetCourses() ([]Course, error) {
	resp, err := c.doRequest("GET", c.baseURL.JoinPath("api/v1/courses"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var courses []Course
	if err := json.NewDecoder(resp.Body).Decode(&courses); err != nil {
		return nil, fmt.Errorf("failed to decode courses: %w", err)
	}
	return courses, nil
}

// GetAssignments fetches the list of assignments for a course.
func (c *Client) GetAssignments(courseID string) ([]Assignment, error) {
	u := c.baseURL.JoinPath("api/v1/courses", url.PathEscape(courseID), "assignments")
	resp, err := c.doRequest("GET", u)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var assignments []Assignment
	if err := json.NewDecoder(resp.Body).Decode(&assignments); err != nil {
		return nil, fmt.Errorf("failed to decode assignments: %w", err)
	}
	return assignments, nil
}

// GetAssignmentRepos fetches the list of repositories for an assignment.
func (c *Client) GetAssignmentRepos(assignmentID string) ([]Repo, error) {
	u := c.baseURL.JoinPath("api/v1/assignments", url.PathEscape(assignmentID), "repos")
	resp, err := c.doRequest("GET", u)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var repos []Repo
	if err := json.NewDecoder(resp.Body).Decode(&repos); err != nil {
		return nil, fmt.Errorf("failed to decode repos: %w", err)
	}

	// Post-process to ensure names are populated
	for i := range repos {
		if repos[i].Name == "" || repos[i].Name == "unknown" {
			repos[i].Name = extractRepoName(repos[i].URL)
		}
	}

	return repos, nil
}

// extractRepoName extracts the repository name from a git URL.
func extractRepoName(repoURL string) string {
	repoURL = strings.TrimSuffix(repoURL, ".git")
	repoURL = strings.TrimSuffix(repoURL, "/")
	if idx := strings.LastIndex(repoURL, "/"); idx >= 0 {
		repoURL = repoURL[idx+1:]
	}
	if idx := strings.LastIndex(repoURL, ":"); idx >= 0 {
		repoURL = repoURL[idx+1:]
	}
	return repoURL
}
