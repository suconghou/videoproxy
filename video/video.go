package video

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/suconghou/videoproxy/cache"
	"github.com/suconghou/videoproxy/request"
	"github.com/suconghou/videoproxy/util"

	"github.com/suconghou/youtubevideoparser"
)

var (
	preferList          = "18,59,22,37,243,134,396,244,135,397,247,136,302,398,248,137,242,133,395,278,598,160,597"
	imageClient         = util.MakeClient("IMAGE_PROXY", time.Minute)
	videoClient         = util.MakeClient("VIDEO_PROXY", time.Minute)
	youtubeImageHostMap = map[string]string{
		"jpg":  "http://i.ytimg.com/vi/",
		"webp": "http://i.ytimg.com/vi_webp/",
	}
	r1 int
	r2 int
)

type resp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

func init() {
	codepass := os.Getenv("CODE_PASS")
	if strings.Contains(codepass, ",") {
		arr := strings.Split(codepass, ",")
		var err error
		if r1, err = strconv.Atoi(arr[0]); err == nil {
			r2, _ = strconv.Atoi(arr[1])
		}
	}
}

func getinfo(id string) (*youtubevideoparser.VideoInfo, error) {
	return youtubevideoparser.Parse(id, videoClient)
}

// Image proxy yputube image , default/mqdefault/hqdefault/sddefault/maxresdefault
func Image(w http.ResponseWriter, r *http.Request, match []string) error {
	var (
		id  = match[1]
		ext = match[2]
		url = fmt.Sprintf("%s%s/%s.%s", youtubeImageHostMap[ext], id, "mqdefault", ext)
	)
	return request.Pipe(w, r, url, imageClient, nil)
}

// GetInfo for info
func GetInfo(w http.ResponseWriter, r *http.Request, match []string) error {
	info, err := getinfo(match[1])
	if err != nil {
		_, _ = util.JSONPut(w, resp{-1, err.Error()}, http.StatusInternalServerError, 1)
		return err
	}
	switch match[2] {
	case "mpd":
		return outPutMpd(w, r, info)
	case "xml":
		return outPutTimedText(w, r, info)
	}
	if r.URL.Query().Get("info") == "all" {
		_, err = util.JSONPut(w, info, http.StatusOK, 864000)
		return err
	}
	bs, err := copyclean(info)
	if err != nil {
		_, _ = util.JSONPut(w, resp{-1, err.Error()}, http.StatusInternalServerError, 1)
		return err
	}
	_, err = util.JSONPut(w, bs, http.StatusOK, 864000)
	return err
}

// deep clone此对象,然后修改(去除易失效的URL字段),然后转为json字符串
func copyclean(info *youtubevideoparser.VideoInfo) ([]byte, error) {
	bs, err := json.Marshal(info)
	if err != nil {
		return nil, err
	}
	var v youtubevideoparser.VideoInfo
	if err = json.Unmarshal(bs, &v); err != nil {
		return nil, err
	}
	for _, i := range v.Captions {
		i.URL = ""
	}
	for _, s := range v.Streams {
		s.URL = ""
	}
	return json.Marshal(v)
}

// ProxyAuto find playable a&v stream
func ProxyAuto(w http.ResponseWriter, r *http.Request, match []string) error {
	var (
		query     = r.URL.Query()
		info, err = getinfo(match[1])
	)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return err
	}
	var s = findItem(info, query.Get("prefer"))
	if s == nil {
		http.NotFound(w, r)
		return nil
	}
	var filename = ""
	if query.Get("download") == "1" {
		if strings.Contains(s.Type, "mp4") {
			filename = fmt.Sprintf("%s.%s", info.Title, "mp4")
		} else {
			filename = fmt.Sprintf("%s.%s", info.Title, "webm")
		}
	}
	return request.Pipe(w, r, s.URL, videoClient, func(res, to http.Header) {
		if filename != "" {
			name := url.PathEscape(filename)
			to.Set("Content-Disposition", fmt.Sprintf("attachment;filename* = UTF-8''%s", name))
		}
	})
}

func findItem(info *youtubevideoparser.VideoInfo, prefers string) *youtubevideoparser.StreamItem {
	for itag := range strings.SplitSeq(prefers+","+preferList, ",") {
		if v, ok := info.Streams[itag]; ok {
			if v.URL != "" {
				return v
			}
		}
	}
	for _, v := range info.Streams {
		if v.URL != "" {
			return v
		}
	}
	return nil
}

// ProxyOne proxy whole video, if has range process range request for dash player
func ProxyOne(w http.ResponseWriter, r *http.Request, match []string) error {
	return proxy(w, r, match[1], match[2], "")
}

// ProxyPart proxy a range part
func ProxyPart(w http.ResponseWriter, r *http.Request, match []string) error {
	return proxy(w, r, match[1], match[2], match[3])
}

// proxy proxy a range part
func proxy(w http.ResponseWriter, r *http.Request, id string, itag string, ts string) error {
	var (
		info, err = getinfo(id)
	)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return err
	}
	s := info.Streams[itag]
	if s == nil {
		http.NotFound(w, r)
		return nil
	}
	if ts == "" {
		return request.Pipe(w, r, s.URL, videoClient, nil)
	}
	return request.ProxyData(w, r, s.URL+"&range="+ts, videoClient)
}

// AuthCode decode vid if encoded
func AuthCode(handler func(http.ResponseWriter, *http.Request, []string) error) func(http.ResponseWriter, *http.Request, []string) error {
	return func(w http.ResponseWriter, r *http.Request, match []string) error {
		if r1 > 0 && r2 > 0 {
			vid, err := util.DecodeVid(match[1], r1, r2)
			if err != nil {
				http.Error(w, "bad request", http.StatusForbidden)
				return err
			}
			match[1] = vid
		}
		if !cache.InWhiteList(match[1]) {
			w.WriteHeader(http.StatusNoContent)
			return nil
		}
		return handler(w, r, match)
	}
}
