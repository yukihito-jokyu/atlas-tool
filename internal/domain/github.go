package domain

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var (
	// ErrNotGitHubURL は、GitHub のリポジトリの URL として読めないことを表す。
	ErrNotGitHubURL = errors.New("not a GitHub repository URL")
	// ErrCredentialsInURL は、URL に名前かトークンが入っていることを表す。
	ErrCredentialsInURL = errors.New("URL contains credentials")
)

// git に渡す URL を入れたものから組み立て直すので、- で始まる名前で、git に引数と読ませない。
var (
	githubOwner = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)
	githubName  = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._-]*$`)
)

// GitHubRepo は、GitHub のリポジトリ。
type GitHubRepo struct {
	Owner string
	Name  string
	// SSH は、git@github.com: の形で入れたこと。取得にも ssh を使う。
	SSH bool
}

// ParseGitHubURL は、https://github.com/持ち主/名前、github.com/持ち主/名前、git@github.com:持ち主/名前 の形の URL を読む。
// 末尾の .git と / は除く。返すエラーには、資格情報が入るおそれがあるので、入れたものを含めない。
func ParseGitHubURL(location string) (GitHubRepo, error) {
	if path, ok := strings.CutPrefix(location, "git@github.com:"); ok {
		return parseGitHubPath(path, true)
	}

	if strings.HasPrefix(location, "github.com/") {
		location = "https://" + location
	}

	u, err := url.Parse(location)
	if err != nil {
		return GitHubRepo{}, ErrNotGitHubURL
	}

	if _, hasPassword := u.User.Password(); hasPassword || (u.User != nil && u.Scheme != "ssh") {
		return GitHubRepo{}, ErrCredentialsInURL
	}

	if u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.RawQuery != "" || u.Fragment != "" ||
		u.ForceQuery || !strings.HasPrefix(u.Path, "/") {
		return GitHubRepo{}, ErrNotGitHubURL
	}

	return parseGitHubPath(u.Path[1:], false)
}

func parseGitHubPath(path string, ssh bool) (GitHubRepo, error) {
	owner, name, ok := strings.Cut(strings.TrimSuffix(strings.TrimSuffix(path, "/"), ".git"), "/")
	if !ok || !githubOwner.MatchString(owner) || !githubName.MatchString(name) || name == "." || name == ".." {
		return GitHubRepo{}, ErrNotGitHubURL
	}

	return GitHubRepo{Owner: owner, Name: name, SSH: ssh}, nil
}

// CloneURL は、git で取得するときの URL を返す。
func (r GitHubRepo) CloneURL() string {
	if r.SSH {
		return "git@github.com:" + r.Owner + "/" + r.Name + ".git"
	}

	return "https://github.com/" + r.Owner + "/" + r.Name
}

// Same は、r と other が同じリポジトリかを返す。GitHub は、持ち主と名前の大文字と小文字を区別しない。
func (r GitHubRepo) Same(other GitHubRepo) bool {
	return strings.EqualFold(r.Owner, other.Owner) && strings.EqualFold(r.Name, other.Name)
}
