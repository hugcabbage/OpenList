package sonicbit

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/OpenListTeam/OpenList/v4/drivers/base"
	"github.com/OpenListTeam/OpenList/v4/internal/op"
	"github.com/OpenListTeam/OpenList/v4/pkg/cookie"
	"github.com/OpenListTeam/OpenList/v4/pkg/utils"
	"github.com/go-resty/resty/v2"
)

// SonicBit rejects requests that look like a browser but lack the Sec-Fetch-*
// headers a browser always sends ("This app isn't supported").
var browserHeaders = map[string]string{
	"Accept":         "application/json",
	"Sec-Fetch-Dest": "empty",
	"Sec-Fetch-Mode": "cors",
	"Sec-Fetch-Site": "same-origin",
}

func pathInfo(p string) []PathSeg {
	p = strings.Trim(utils.FixAndCleanPath(p), "/")
	if p == "" {
		return []PathSeg{}
	}
	names := strings.Split(p, "/")
	segs := make([]PathSeg, 0, len(names))
	for i, name := range names {
		segs = append(segs, PathSeg{
			Key:  "/" + strings.Join(names[:i+1], "/"),
			Name: name,
		})
	}
	return segs
}

func (d *SonicBit) newRequest(ctx context.Context) *resty.Request {
	return base.RestyClient.R().
		SetContext(ctx).
		SetHeaders(browserHeaders).
		SetHeaders(map[string]string{
			"Cookie":  "sb_jwt=" + d.SBJWT,
			"Origin":  baseURL,
			"Referer": baseURL + "/drive",
		})
}

func (d *SonicBit) login(ctx context.Context) error {
	var resp loginResp
	res, err := base.RestyClient.R().
		SetContext(ctx).
		SetHeaders(browserHeaders).
		SetHeaders(map[string]string{
			"Origin":  baseURL,
			"Referer": baseURL + "/drive",
		}).
		SetBody(base.Json{
			"email":    d.Email,
			"password": d.Password,
			"remember": true,
		}).
		SetResult(&resp).
		Post(baseURL + "/api/auth/login")
	if err != nil {
		return err
	}
	if !resp.Ok {
		if resp.Require2FA {
			return fmt.Errorf("account requires 2FA, please fill the sb_jwt field instead")
		}
		msg := resp.Msg
		if msg == "" {
			msg = res.String()
		}
		return fmt.Errorf("login failed: %s", msg)
	}
	c := cookie.GetCookie(res.Cookies(), "sb_jwt")
	if c == nil || c.Value == "" {
		return fmt.Errorf("login succeeded but no sb_jwt cookie returned")
	}
	d.SBJWT = c.Value
	op.MustSaveDriverStorage(d)
	return nil
}

func (d *SonicBit) request(ctx context.Context, method, api string, body any, out any) error {
	for attempt := 0; attempt < 2; attempt++ {
		req := d.newRequest(ctx)
		if body != nil {
			req.SetBody(body)
		}
		var resp baseResp
		req.SetResult(&resp)
		res, err := req.Execute(method, baseURL+api)
		if err != nil {
			return err
		}
		if res.StatusCode() == http.StatusUnauthorized && attempt == 0 && d.Email != "" && d.Password != "" {
			if err := d.login(ctx); err != nil {
				return err
			}
			continue
		}
		if res.IsError() {
			if msg := resp.errMsg(); msg != "" {
				return errors.New(msg)
			}
			return fmt.Errorf("%s %s failed: %s", method, api, res.Status())
		}
		if !resp.failed() {
			if out != nil && len(resp.Result) > 0 && string(resp.Result) != "null" {
				if err := utils.Json.Unmarshal(resp.Result, out); err != nil {
					return err
				}
			}
			return nil
		}
	}
	return errors.New("unauthorized")
}
