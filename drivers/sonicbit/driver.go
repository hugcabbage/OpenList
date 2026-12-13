package sonicbit

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"strconv"
	"time"

	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/model"
	"github.com/OpenListTeam/OpenList/v4/pkg/utils"
)

const maxUploadSize = 1 << 30 // 1 GiB, upload limit enforced by the server

type SonicBit struct {
	model.Storage
	Addition
}

func (d *SonicBit) Config() driver.Config {
	return config
}

func (d *SonicBit) GetAddition() driver.Additional {
	return &d.Addition
}

func (d *SonicBit) Init(ctx context.Context) error {
	d.RootFolderPath = utils.FixAndCleanPath(d.RootFolderPath)
	if d.SBJWT != "" {
		return nil
	}
	if d.Email != "" && d.Password != "" {
		return d.login(ctx)
	}
	return fmt.Errorf("email + password or sb_jwt is required")
}

func (d *SonicBit) Drop(ctx context.Context) error {
	return nil
}

func (d *SonicBit) List(ctx context.Context, dir model.Obj, args model.ListArgs) ([]model.Obj, error) {
	dirPath := utils.FixAndCleanPath(dir.GetPath())
	var files []File
	err := d.request(ctx, http.MethodPost, "/api/drive/list", map[string]any{
		"pathInfo": pathInfo(dirPath),
	}, &files)
	if err != nil {
		return nil, err
	}
	objs := make([]model.Obj, 0, len(files))
	for _, f := range files {
		size := f.Size
		if f.IsDirectory {
			size = 0
		}
		objs = append(objs, &model.Object{
			ID:       strconv.FormatInt(f.Inode, 10),
			Path:     path.Join(dirPath, f.Name),
			Name:     f.Name,
			Size:     size,
			Modified: parseTimestamp(f.DateModifiedTS),
			IsFolder: f.IsDirectory,
		})
	}
	return objs, nil
}

func (d *SonicBit) Link(ctx context.Context, file model.Obj, args model.LinkArgs) (*model.Link, error) {
	filePath := utils.FixAndCleanPath(file.GetPath())
	f, err := d.getFile(ctx, filePath)
	if err != nil {
		return nil, err
	}
	if f.DLURL == "" {
		return nil, fmt.Errorf("no download url for %s", file.GetName())
	}
	return &model.Link{URL: f.DLURL}, nil
}

func (d *SonicBit) MakeDir(ctx context.Context, parentDir model.Obj, dirName string) (model.Obj, error) {
	parentPath := utils.FixAndCleanPath(parentDir.GetPath())
	err := d.request(ctx, http.MethodPost, "/api/drive/create-folder", map[string]any{
		"pathInfo": pathInfo(parentPath),
		"name":     dirName,
	}, nil)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	return &model.Object{
		Path:     path.Join(parentPath, dirName),
		Name:     dirName,
		IsFolder: true,
		Modified: now,
		Ctime:    now,
	}, nil
}

func (d *SonicBit) Move(ctx context.Context, srcObj, dstDir model.Obj) error {
	return d.request(ctx, http.MethodPost, "/api/drive/move", map[string]any{
		"items": []map[string]any{{
			"source":      pathInfo(srcObj.GetPath()),
			"isDirectory": srcObj.IsDir(),
		}},
		"destinationPathInfo": pathInfo(dstDir.GetPath()),
	}, nil)
}

func (d *SonicBit) Rename(ctx context.Context, srcObj model.Obj, newName string) error {
	return d.request(ctx, http.MethodPost, "/api/drive/rename", map[string]any{
		"pathInfo":    pathInfo(srcObj.GetPath()),
		"isDirectory": srcObj.IsDir(),
		"name":        newName,
	}, nil)
}

func (d *SonicBit) Copy(ctx context.Context, srcObj, dstDir model.Obj) error {
	return d.request(ctx, http.MethodPost, "/api/drive/copy", map[string]any{
		"items": []map[string]any{{
			"source":      pathInfo(srcObj.GetPath()),
			"isDirectory": srcObj.IsDir(),
		}},
		"destinationPathInfo": pathInfo(dstDir.GetPath()),
	}, nil)
}

func (d *SonicBit) Remove(ctx context.Context, obj model.Obj) error {
	inode, err := strconv.ParseInt(obj.GetID(), 10, 64)
	if err != nil || inode <= 0 {
		f, err := d.getFile(ctx, obj.GetPath())
		if err != nil {
			return err
		}
		inode = f.Inode
	}
	item := map[string]any{
		"pathInfo":    pathInfo(obj.GetPath()),
		"isDirectory": obj.IsDir(),
	}
	if inode > 0 {
		item["in"] = inode
	}
	return d.request(ctx, http.MethodPost, "/api/drive/delete", map[string]any{
		"items": []map[string]any{item},
	}, nil)
}

func (d *SonicBit) Put(ctx context.Context, dstDir model.Obj, s model.FileStreamer, up driver.UpdateProgress) error {
	if s.GetSize() == 0 {
		return fmt.Errorf("empty files are not supported")
	}
	if s.GetSize() > maxUploadSize {
		return fmt.Errorf("file exceeds the 1 GiB per-file limit")
	}
	mime := s.GetMimetype()
	if mime == "" {
		mime = "application/octet-stream"
	}
	reader := driver.NewLimitedUploadStream(ctx, &driver.ReaderUpdatingProgress{
		Reader:         s,
		UpdateProgress: up,
	})
	var resp baseResp
	res, err := d.newRequest(ctx).
		SetHeader("Content-Type", mime).
		SetQueryParams(map[string]string{
			"name": s.GetName(),
			"size": strconv.FormatInt(s.GetSize(), 10),
			"type": mime,
			"path": utils.FixAndCleanPath(dstDir.GetPath()),
		}).
		SetBody(reader).
		SetResult(&resp).
		Post(baseURL + "/api/drive/upload")
	if err != nil {
		return err
	}
	if res.IsError() || resp.failed() {
		msg := resp.errMsg()
		if msg == "" {
			msg = res.Status()
		}
		return fmt.Errorf("upload failed: %s", msg)
	}
	return nil
}

func (d *SonicBit) GetDetails(ctx context.Context) (*model.StorageDetails, error) {
	res, err := d.newRequest(ctx).Get(baseURL + "/api/storage")
	if err != nil {
		return nil, err
	}
	if res.IsError() {
		return nil, fmt.Errorf("get storage failed: %s", res.Status())
	}
	var s storageResp
	if err := utils.Json.Unmarshal(res.Body(), &s); err != nil {
		return nil, err
	}
	return &model.StorageDetails{
		DiskUsage: model.DiskUsage{
			TotalSpace: s.TotalBytes,
			UsedSpace:  s.UsedBytes,
		},
	}, nil
}

func (d *SonicBit) getFile(ctx context.Context, filePath string) (*File, error) {
	parent := path.Dir(utils.FixAndCleanPath(filePath))
	var files []File
	err := d.request(ctx, http.MethodPost, "/api/drive/list", map[string]any{
		"pathInfo": pathInfo(parent),
	}, &files)
	if err != nil {
		return nil, err
	}
	name := path.Base(filePath)
	for i := range files {
		if files[i].Name == name {
			return &files[i], nil
		}
	}
	return nil, fmt.Errorf("%s not found", filePath)
}

func parseTimestamp(ts int64) time.Time {
	if ts <= 0 {
		return time.Time{}
	}
	if ts > 1e12 {
		return time.UnixMilli(ts)
	}
	return time.Unix(ts, 0)
}

var _ driver.Driver = (*SonicBit)(nil)
