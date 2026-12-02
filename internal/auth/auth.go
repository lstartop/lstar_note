// Package auth implements the PAT based GitHub / Gitee clients (FR-2).
package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"md-git-notes/internal/errs"
)

// Provider identifiers.
const (
	ProviderGitHub = "github"
	ProviderGitee  = "gitee"
)

// Host returns the web host of a provider.
func Host(provider string) string {
	if provider == ProviderGitee {
		return "gitee.com"
	}
	return "github.com"
}

// User is the authenticated account info returned by /user.
type User struct {
	Login    string `json:"login"`
	Avatar   string `json:"avatar"`
	Provider string `json:"provider"`
	Host     string `json:"host"`
}

// Repo is a remote repository entry.
type Repo struct {
	Name          string `json:"name"`
	FullName      string `json:"fullName"`
	Owner         string `json:"owner"`
	Private       bool   `json:"private"`
	CloneURL      string `json:"cloneUrl"`
	DefaultBranch string `json:"defaultBranch"`
}

var client = &http.Client{Timeout: 20 * time.Second}

func apiBase(provider string) string {
	if provider == ProviderGitee {
		return "https://gitee.com/api/v5"
	}
	return "https://api.github.com"
}

func newRequest(provider, method, p, token string, body any) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, apiBase(provider)+p, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "MD-Git-Notes")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if provider == ProviderGitee {
		q := req.URL.Query()
		q.Set("access_token", token)
		req.URL.RawQuery = q.Encode()
	} else {
		req.Header.Set("Authorization", "token "+token)
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	}
	return req, nil
}

func do(req *http.Request) ([]byte, error) {
	resp, err := client.Do(req)
	if err != nil {
		return nil, errs.Wrap(errs.CodeNetwork, "无法连接服务器，请检查网络后重试", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated:
		return raw, nil
	case http.StatusUnauthorized:
		return nil, errs.New(errs.CodeTokenInvalid, "Token 无效或已过期，请重新生成")
	case http.StatusForbidden:
		return nil, errs.New(errs.CodeNoPermission, "权限不足，请确认 Token 勾选了 repo / projects 权限")
	case http.StatusNotFound:
		return nil, errs.New(errs.CodeRepoNotFound, "仓库不存在或无访问权限")
	}
	return nil, errs.Newf(errs.CodeUnknown, "服务器返回异常（%d）", resp.StatusCode)
}

type ghUser struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatar_url"`
}

// FetchUser validates a token via GET /user (FR-2.3).
func FetchUser(provider, token string) (User, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return User{}, errs.New(errs.CodeNotLoggedIn, "请填写 Personal Access Token")
	}
	req, err := newRequest(provider, http.MethodGet, "/user", token, nil)
	if err != nil {
		return User{}, errs.Wrap(errs.CodeNetwork, "请求构造失败", err)
	}
	raw, err := do(req)
	if err != nil {
		return User{}, err
	}
	var u ghUser
	if err := json.Unmarshal(raw, &u); err != nil || u.Login == "" {
		return User{}, errs.New(errs.CodeTokenInvalid, "Token 无效或已过期，请重新生成")
	}
	return User{Login: u.Login, Avatar: u.AvatarURL, Provider: provider, Host: Host(provider)}, nil
}

type ghRepo struct {
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	Private       bool   `json:"private"`
	CloneURL      string `json:"clone_url"`
	HTMLURL       string `json:"html_url"`
	DefaultBranch string `json:"default_branch"`
	Owner         struct {
		Login string `json:"login"`
	} `json:"owner"`
	Namespace struct {
		Path string `json:"path"`
	} `json:"namespace"`
}

// ListRepos returns one page (100 items) of repositories (FR-3.2).
func ListRepos(provider, token string, page int) ([]Repo, error) {
	if page <= 0 {
		page = 1
	}
	p := "/user/repos?per_page=100&sort=updated&page=" + strconv.Itoa(page)
	if provider == ProviderGitee {
		p = "/user/repos?per_page=100&sort=updated&page=" + strconv.Itoa(page)
	}
	req, err := newRequest(provider, http.MethodGet, p, token, nil)
	if err != nil {
		return nil, errs.Wrap(errs.CodeNetwork, "请求构造失败", err)
	}
	raw, err := do(req)
	if err != nil {
		return nil, err
	}
	var list []ghRepo
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, errs.Wrap(errs.CodeUnknown, "解析仓库列表失败", err)
	}
	out := make([]Repo, 0, len(list))
	for _, r := range list {
		clone := r.CloneURL
		if clone == "" && r.HTMLURL != "" {
			clone = strings.TrimSuffix(r.HTMLURL, "/") + ".git"
		}
		owner := r.Owner.Login
		if owner == "" {
			owner = r.Namespace.Path
		}
		if owner == "" && strings.Contains(r.FullName, "/") {
			owner = strings.SplitN(r.FullName, "/", 2)[0]
		}
		branch := r.DefaultBranch
		if branch == "" {
			branch = "main"
		}
		out = append(out, Repo{
			Name:          r.Name,
			FullName:      r.FullName,
			Owner:         owner,
			Private:       r.Private,
			CloneURL:      clone,
			DefaultBranch: branch,
		})
	}
	return out, nil
}

// CreateRepo creates a repository and returns its clone URL (FR-3.1).
func CreateRepo(provider, token, name string, private, autoInit bool) (Repo, error) {
	body := map[string]any{
		"name":      name,
		"private":   private,
		"auto_init": autoInit,
	}
	req, err := newRequest(provider, http.MethodPost, "/user/repos", token, body)
	if err != nil {
		return Repo{}, errs.Wrap(errs.CodeNetwork, "请求构造失败", err)
	}
	raw, err := do(req)
	if err != nil {
		return Repo{}, err
	}
	var r ghRepo
	if err := json.Unmarshal(raw, &r); err != nil {
		return Repo{}, errs.Wrap(errs.CodeUnknown, "解析创建结果失败", err)
	}
	clone := r.CloneURL
	if clone == "" && r.HTMLURL != "" {
		clone = strings.TrimSuffix(r.HTMLURL, "/") + ".git"
	}
	owner := r.Owner.Login
	if owner == "" {
		owner = r.Namespace.Path
	}
	branch := r.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	return Repo{Name: r.Name, FullName: r.FullName, Owner: owner, Private: r.Private, CloneURL: clone, DefaultBranch: branch}, nil
}

// ParseRemoteURL extracts host / owner / repo from an https git URL (FR-3.2).
func ParseRemoteURL(raw string) (host, owner, repo, normalized string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", "", "", errs.New(errs.CodePathInvalid, "请填写仓库地址")
	}
	if strings.HasPrefix(s, "git@") || strings.HasPrefix(s, "ssh://") {
		return "", "", "", "", errs.New(errs.CodePathInvalid, "v1 不支持 SSH 地址，请使用 https 地址")
	}
	u, perr := url.Parse(s)
	if perr != nil || u.Host == "" {
		return "", "", "", "", errs.New(errs.CodePathInvalid, "仓库地址格式不正确")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", "", "", "", errs.New(errs.CodePathInvalid, "仓库地址必须以 https:// 开头")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return "", "", "", "", errs.New(errs.CodePathInvalid, "仓库地址缺少 owner/repo")
	}
	owner = parts[0]
	// A pasted address often already carries the suffix the placeholder shows,
	// so strip every ".git" rather than one: "repo.git.git" must not end up as
	// the path we ask the server for (which answers 404 and reads like a
	// missing repository).
	repo = parts[1]
	for strings.HasSuffix(strings.ToLower(repo), ".git") {
		repo = repo[:len(repo)-len(".git")]
	}
	if owner == "" || repo == "" {
		return "", "", "", "", errs.New(errs.CodePathInvalid, "仓库地址缺少 owner/repo")
	}
	host = u.Host
	normalized = fmt.Sprintf("https://%s/%s/%s.git", host, owner, repo)
	return host, owner, repo, normalized, nil
}

// MaskRemoteURL hides credentials for display purposes.
func MaskRemoteURL(normalized string) string {
	u, err := url.Parse(normalized)
	if err != nil || u.Host == "" {
		return normalized
	}
	return "https://***@" + u.Host + u.Path
}

// DetectProvider guesses the provider from a host name.
func DetectProvider(host string) string {
	if strings.Contains(strings.ToLower(host), "gitee") {
		return ProviderGitee
	}
	return ProviderGitHub
}
