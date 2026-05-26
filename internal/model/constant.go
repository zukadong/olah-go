package model

// Repo types supported by HuggingFace.
const (
	RepoTypeModels   = "models"
	RepoTypeDatasets = "datasets"
	RepoTypeSpaces   = "spaces"
)

// RepoTypesMapping maps valid repo type strings.
var RepoTypesMapping = map[string]bool{
	RepoTypeModels:   true,
	RepoTypeDatasets: true,
	RepoTypeSpaces:   true,
}

// HTTP method constants.
const (
	MethodHead = "head"
	MethodGet  = "get"
)

// HuggingFace header keys.
const (
	HeaderXRepoCommit   = "x-repo-commit"
	HeaderXLinkedEtag   = "x-linked-etag"
	HeaderXLinkedSize   = "x-linked-size"
	HeaderXXetHash      = "x-xet-hash"
	HeaderLocation      = "location"
	HeaderLink          = "link"
	HeaderContentLength = "content-length"
	HeaderContentRange  = "content-range"
	HeaderContentType   = "content-type"
	HeaderAuthorization = "authorization"
	HeaderRange         = "range"
	HeaderEtag          = "etag"
)

// Cache clean strategies.
const (
	CleanStrategyLRU        = "LRU"
	CleanStrategyFIFO       = "FIFO"
	CleanStrategyLargeFirst = "LARGE_FIRST"
)

// Response channel size for streaming.
const RespChanSize = 100

// Max file size for direct HTTP download (50GB), above this use xet/location.
const MaxHTTPDownloadSize = 50 * 1000 * 1000 * 1000

// Minimum file size to trigger background caching (10MB).
const MinCacheFileSize = 10 * 1024 * 1024
