package kesi

type LatestPublishedRelease struct {
	RepoName  string `json:"repoName"`
	GroupName string `json:"groupName"`
	TagName   string `json:"tagName"`
	Assets    []struct {
		Name string `json:"name"`
		Url  string `json:"url"`
	} `json:"assets"`
}
