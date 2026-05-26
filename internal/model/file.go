package model

// FileMeta holds metadata about a cached file.
type FileMeta struct {
	Etag     string `json:"etag"`
	Commit   string `json:"commit"`
	Location string `json:"location"`
	Size     int64  `json:"size"`
	LfsOid   string `json:"lfs_oid,omitempty"`
	XXetHash string `json:"x_xet_hash,omitempty"`
	Link     string `json:"link,omitempty"`
	Address  string `json:"address,omitempty"`
}

// PathsInfo represents file path information from HuggingFace API.
type PathsInfo struct {
	Type string   `json:"type"`
	Oid  string   `json:"oid"`
	Size int64    `json:"size"`
	Path string   `json:"path"`
	Lfs  *LfsInfo `json:"lfs,omitempty"`

	// Extended fields for resolve (not serialized to JSON for upstream)
	Location string `json:"-"`
	XXetHash string `json:"-"`
	Link     string `json:"-"`
}

// LfsInfo represents LFS metadata.
type LfsInfo struct {
	Oid         string `json:"oid"`
	Size        int64  `json:"size"`
	PointerSize int64  `json:"pointerSize,omitempty"`
}

// CommitSha represents the commit SHA response from HuggingFace.
type CommitSha struct {
	Sha      string `json:"sha"`
	Siblings []struct {
		Rfilename string `json:"rfilename"`
	} `json:"siblings"`
	UsedStorage int64 `json:"usedStorage"`
}

// CacheContent represents cached API response content.
type CacheContent struct {
	StatusCode    int               `json:"statusCode"`
	Headers       map[string]string `json:"headers"`
	Content       []byte            `json:"content"`
	OriginContent []byte            `json:"-"`
}

// FileStat holds file statistics for cache cleanup.
type FileStat struct {
	FilePath string
	Size     int64
	ATime    int64
	MTime    int64
}

// FileStats is a sortable slice of FileStat.
type FileStats []*FileStat

func (f FileStats) Len() int { return len(f) }

func (f FileStats) Less(i, j int) bool {
	if f[i].ATime != f[j].ATime {
		return f[i].ATime < f[j].ATime
	}
	if f[i].MTime != f[j].MTime {
		return f[i].MTime < f[j].MTime
	}
	return f[i].Size > f[j].Size
}

func (f FileStats) Swap(i, j int) { f[i], f[j] = f[j], f[i] }

// FileDescribe represents a file/directory entry in repository listing.
type FileDescribe struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	IsDir bool   `json:"isDir"`
	Link  string `json:"link,omitempty"`
}
