package sonicbit

import "encoding/json"

const baseURL = "https://my.sonicbit.net"

type PathSeg struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type File struct {
	Name           string `json:"name"`
	Size           int64  `json:"size"`
	DLURL          string `json:"dlurl"`
	DateModifiedTS int64  `json:"dateModifiedTS"`
	IsDirectory    bool   `json:"isDirectory"`
	Inode          int64  `json:"in"`
}

type baseResp struct {
	Success *bool           `json:"success"`
	Result  json.RawMessage `json:"result"`
	Msg     string          `json:"msg"`
	Message string          `json:"message"`
}

func (r *baseResp) failed() bool {
	return r.Success != nil && !*r.Success
}

func (r *baseResp) errMsg() string {
	if r.Msg != "" {
		return r.Msg
	}
	return r.Message
}

type loginResp struct {
	Ok         bool   `json:"ok"`
	Msg        string `json:"msg"`
	Require2FA bool   `json:"require2fa"`
}

type storageResp struct {
	UsedBytes  int64 `json:"usedBytes"`
	TotalBytes int64 `json:"totalBytes"`
}
