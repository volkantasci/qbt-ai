package model

// Category is one qBittorrent category.
type Category struct {
	Name             string  `json:"name" desc:"Subcategories use / as separator, for example movies/4k."`
	SavePath         *string `json:"save_path" desc:"Directory for this category's torrents; null means the default save path plus the category name."`
	DownloadPath     *string `json:"download_path" desc:"Directory for incomplete data; null unless download_path_mode is custom."`
	DownloadPathMode string  `json:"download_path_mode" enum:"default,custom,disabled" desc:"default follows the global setting."`
	TorrentCount     int     `json:"torrent_count" desc:"Torrents currently in the category."`
}

// CategoryList is the output of `category list`.
type CategoryList struct {
	Count      int        `json:"count"`
	Categories []Category `json:"categories"`
}

// TagInfo is one tag with its usage.
type TagInfo struct {
	Name         string `json:"name"`
	TorrentCount int    `json:"torrent_count" desc:"Torrents that carry the tag."`
}

// TagList is the output of `tag list`.
type TagList struct {
	Count int       `json:"count"`
	Tags  []TagInfo `json:"tags"`
}
