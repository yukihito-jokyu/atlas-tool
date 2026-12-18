package domain

import (
	"errors"
	"testing"
)

func TestParseGitHubURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in       string
		cloneURL string
	}{
		{"https://github.com/golang/example", "https://github.com/golang/example"},
		{"https://github.com/golang/example.git", "https://github.com/golang/example"},
		{"https://github.com/golang/example/", "https://github.com/golang/example"},
		{"https://GitHub.com/Golang/Example", "https://github.com/Golang/Example"},
		{"github.com/golang/example", "https://github.com/golang/example"},
		{"git@github.com:golang/example.git", "git@github.com:golang/example.git"},
		{"git@github.com:golang/example", "git@github.com:golang/example.git"},
		{"https://github.com/my-org/my.repo_1", "https://github.com/my-org/my.repo_1"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()

			repo, err := ParseGitHubURL(tt.in)
			if err != nil || repo.CloneURL() != tt.cloneURL {
				t.Errorf("ParseGitHubURL(%q) = %q, %v, want %q", tt.in, repo.CloneURL(), err, tt.cloneURL)
			}
		})
	}
}

func TestParseGitHubURLRefuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want error
	}{
		{"https://user:token@github.com/golang/example", ErrCredentialsInURL},
		{"https://token@github.com/golang/example", ErrCredentialsInURL},
		{"http://user:token@github.com/golang/example", ErrCredentialsInURL},
		{"ssh://git:token@github.com/golang/example", ErrCredentialsInURL},
		{"https://gitlab.com/golang/example", ErrNotGitHubURL},
		{"http://github.com/golang/example", ErrNotGitHubURL},
		{"ssh://git@github.com/golang/example", ErrNotGitHubURL},
		{"file:///tmp/example", ErrNotGitHubURL},
		{"ext::sh -c touch% /tmp/pwned", ErrNotGitHubURL},
		{"https://github.com/golang", ErrNotGitHubURL},
		{"https://github.com/golang/example/tree/main", ErrNotGitHubURL},
		{"https://github.com/golang/example?tab=readme", ErrNotGitHubURL},
		{"https://github.com/golang/example#readme", ErrNotGitHubURL},
		{"https://github.com/-golang/example", ErrNotGitHubURL},
		{"https://github.com/golang/-example", ErrNotGitHubURL},
		{"https://github.com/golang/..", ErrNotGitHubURL},
		{"https://github.com/golang/.git", ErrNotGitHubURL},
		{"git@github.com:golang/ex ample", ErrNotGitHubURL},
		{"git@gitlab.com:golang/example", ErrNotGitHubURL},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()

			if _, err := ParseGitHubURL(tt.in); !errors.Is(err, tt.want) {
				t.Errorf("ParseGitHubURL(%q) error = %v, want %v", tt.in, err, tt.want)
			}
		})
	}
}

func TestGitHubRepoIsTheSameAcrossTheWaysToWriteIt(t *testing.T) {
	t.Parallel()

	a, errA := ParseGitHubURL("https://github.com/Golang/Example.git")
	b, errB := ParseGitHubURL("git@github.com:golang/example")
	c, errC := ParseGitHubURL("https://github.com/golang/example-2")

	if err := errors.Join(errA, errB, errC); err != nil {
		t.Fatal(err)
	}

	if !a.Same(b) {
		t.Errorf("%v and %v differ, want the same repository", a, b)
	}

	if a.Same(c) {
		t.Errorf("%v and %v are the same, want different repositories", a, c)
	}
}
