package video

import (
	"net/http"

	"github.com/suconghou/videoproxy/request"
	"github.com/suconghou/youtubevideoparser"
)

// info 解析存在缓存,此处ProxyCall也缓存
func outPutTimedText(w http.ResponseWriter, r *http.Request, info *youtubevideoparser.VideoInfo) error {
	var (
		useLang = ""
		lang    = r.URL.Query().Get("lang")
		url     = ""
	)
	for _, item := range info.Captions {
		useLang = item.Language
		url = item.URL
		if lang == "" || useLang == lang {
			break
		}
	}
	if url == "" || useLang == "" {
		http.Error(w, "lang not found", http.StatusNotFound)
		return nil
	}
	return request.ProxyCall(w, url, videoClient, r.Header)
}
