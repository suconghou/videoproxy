package cache

import (
	"crypto/tls"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/suconghou/videoproxy/util"
)

var (
	baseURL = os.Getenv("BASE_URL")
	allowed sync.Map
	client  = &http.Client{
		Timeout: time.Minute,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
)

func InWhiteList(vid string) bool {
	if baseURL == "" {
		return true
	}
	if _, ok := allowed.Load(vid); ok {
		return true
	}
	if !allowVideo(vid) {
		return false
	}
	if _, loaded := allowed.LoadOrStore(vid, true); !loaded {
		time.AfterFunc(time.Hour, func() { allowed.Delete(vid) })
	}
	return true
}

// 上游 204 拒绝，200 放行。最后一个上游解析失败返回 500 时，允许本地解析。
func allowVideo(vid string) bool {
	var status int
	for base := range strings.SplitSeq(baseURL, ";") {
		if base == "" {
			continue
		}
		res, err := client.Get(strings.TrimRight(base, "/") + "/" + vid + ".json")
		if err != nil {
			util.Log.Printf("%s %v", vid, err)
			status = 0
			continue
		}
		res.Body.Close()
		status = res.StatusCode
		switch status {
		case http.StatusOK:
			return true
		case http.StatusNoContent:
			return false
		}
	}
	return status == http.StatusInternalServerError
}
