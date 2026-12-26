package backend

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

var version = "2.0"

const repository = "https://github.com/PIKACHUIM/TPMSmartCard"
const releases = repository + "/releases/latest"
const releaseAPI = "https://api.github.com/repos/PIKACHUIM/TPMSmartCard/releases/latest"

var versionDigits = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)*`)

func versionParts(tag string) [4]uint64 {
	var parts [4]uint64
	for i, v := range strings.Split(versionDigits.FindString(tag), ".") {
		if i >= len(parts) {
			break
		}
		parts[i], _ = strconv.ParseUint(v, 10, 64)
	}
	return parts
}
func latestVersion(client *http.Client) (string, error) {
	var last error
	for _, url := range []string{releaseAPI, releases} {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", "TPMSmartCard-Updater")
		resp, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		var tag string
		if url == releaseAPI && resp.StatusCode == http.StatusOK {
			var data struct {
				Tag  string `json:"tag_name"`
				Name string
			}
			if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data) == nil {
				tag = data.Tag
				if tag == "" {
					tag = data.Name
				}
			}
		} else if url == releases && resp.StatusCode >= 300 && resp.StatusCode < 400 {
			if loc, e := resp.Location(); e == nil && loc.Scheme == "https" && loc.Host == "github.com" && strings.HasPrefix(loc.Path, "/PIKACHUIM/TPMSmartCard/releases/tag/") {
				tag = path.Base(loc.Path)
			}
		}
		resp.Body.Close()
		if v := versionDigits.FindString(tag); v != "" {
			return v, nil
		}
		last = fmt.Errorf("GitHub: %s", resp.Status)
	}
	return "", last
}
func (c *Client) about(action string) Result {
	r := Result{Version: version, State: Values{"summary": "TPM Virtual Smart Card Manager   v" + version + "\nPikachu Ren\n" + repository}}
	switch action {
	case "check":
		client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		latest, err := latestVersion(client)
		if err != nil {
			r.Error = fmt.Sprintf(c.labels["msg_set_fail"], err.Error())
			return r
		}
		remote, current := versionParts(latest), versionParts(version)
		if slices.Compare(remote[:], current[:]) > 0 {
			r.Message = fmt.Sprintf(c.labels["msg_set_new"], latest, version)
		} else {
			r.Message = fmt.Sprintf(c.labels["msg_set_latest"], version)
		}
	case "home", "download":
		url := repository
		if action == "download" {
			url = releases
		}
		file, _ := windows.UTF16PtrFromString(url)
		if err := windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL); err != nil {
			r.Error = err.Error()
		}
	}
	return r
}
