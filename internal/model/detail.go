package model

import (
	"sort"
	"time"

	"github.com/volkantasci/qbt-ai/internal/qbt"
)

// File priorities of the qBittorrent API.
var filePriorityNames = map[int]string{0: "skip", 1: "normal", 4: "mixed", 6: "high", 7: "maximum"}

// FilePriorityValue converts a priority name to the API's number.
func FilePriorityValue(name string) (int, bool) {
	for v, n := range filePriorityNames {
		if n == name && n != "mixed" {
			return v, true
		}
	}
	return 0, false
}

// TorrentFile is one file inside a torrent.
type TorrentFile struct {
	Index        int      `json:"index" desc:"File index, used by files set-priority and files download."`
	Path         string   `json:"path" desc:"Path relative to the torrent's save path."`
	Size         int64    `json:"size" desc:"Bytes."`
	Progress     float64  `json:"progress" desc:"0 to 1."`
	Priority     string   `json:"priority" enum:"skip,normal,high,maximum,mixed" desc:"skip means the file is not downloaded."`
	PieceRange   []int    `json:"piece_range" desc:"First and last piece index that hold this file."`
	Availability *float64 `json:"availability" desc:"Share of the file available in the swarm, 0 to 1; null when not applicable."`
}

// TorrentFiles is the output of `torrent files list`.
type TorrentFiles struct {
	Hash  string        `json:"hash"`
	Name  string        `json:"name"`
	Count int           `json:"count"`
	Files []TorrentFile `json:"files"`
}

// FilesFromAPI converts torrents/files.
func FilesFromAPI(files []qbt.TorrentFile) []TorrentFile {
	out := make([]TorrentFile, len(files))
	for i, f := range files {
		prio, ok := filePriorityNames[f.Priority]
		if !ok {
			prio = "normal"
		}
		tf := TorrentFile{Index: f.Index, Path: f.Name, Size: f.Size, Progress: f.Progress, Priority: prio, PieceRange: f.PieceRange}
		if tf.PieceRange == nil {
			tf.PieceRange = []int{}
		}
		if f.Availability >= 0 {
			a := f.Availability
			tf.Availability = &a
		}
		out[i] = tf
	}
	return out
}

// TorrentTrackers is the output of `torrent trackers list`.
type TorrentTrackers struct {
	Hash     string    `json:"hash"`
	Name     string    `json:"name"`
	Count    int       `json:"count"`
	Trackers []Tracker `json:"trackers"`
}

// WebSeed is one web seed (HTTP source) of a torrent.
type WebSeed struct {
	URL string `json:"url"`
}

// TorrentWebSeeds is the output of `torrent webseeds list`.
type TorrentWebSeeds struct {
	Hash     string    `json:"hash"`
	Name     string    `json:"name"`
	Count    int       `json:"count"`
	WebSeeds []WebSeed `json:"webseeds"`
}

// Peer is one connected peer of a torrent.
type Peer struct {
	Address      string  `json:"address" desc:"ip:port, the form accepted by peers add and transfer ban-peers."`
	IP           string  `json:"ip"`
	Port         int     `json:"port"`
	Client       string  `json:"client"`
	Connection   string  `json:"connection" desc:"Connection type, for example BT or uTP."`
	CountryCode  *string `json:"country_code" desc:"null when peer country resolution is off."`
	Flags        string  `json:"flags" desc:"libtorrent peer flags."`
	FlagsDesc    string  `json:"flags_desc" desc:"Explanation of each flag."`
	Progress     float64 `json:"progress" desc:"How much of the torrent the peer has, 0 to 1."`
	DLSpeed      int64   `json:"dl_speed" desc:"Bytes per second we download from the peer."`
	UPSpeed      int64   `json:"up_speed" desc:"Bytes per second we upload to the peer."`
	Downloaded   int64   `json:"downloaded" desc:"Bytes."`
	Uploaded     int64   `json:"uploaded" desc:"Bytes."`
	Relevance    float64 `json:"relevance" desc:"Share of the pieces we still need that this peer has, 0 to 1."`
	Contribution float64 `json:"contribution"`
}

// TorrentPeers is the output of `torrent peers list`.
type TorrentPeers struct {
	Hash  string `json:"hash"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	Peers []Peer `json:"peers"`
}

// APIPeer mirrors one value of sync/torrentPeers.
type APIPeer struct {
	IP           string  `json:"ip"`
	Port         int     `json:"port"`
	Client       string  `json:"client"`
	Connection   string  `json:"connection"`
	CountryCode  string  `json:"country_code"`
	Flags        string  `json:"flags"`
	FlagsDesc    string  `json:"flags_desc"`
	Progress     float64 `json:"progress"`
	DLSpeed      int64   `json:"dl_speed"`
	UPSpeed      int64   `json:"up_speed"`
	Downloaded   int64   `json:"downloaded"`
	Uploaded     int64   `json:"uploaded"`
	Relevance    float64 `json:"relevance"`
	Contribution float64 `json:"contribution"`
}

// PeersFromAPI converts the peers map of sync/torrentPeers, sorted by address.
func PeersFromAPI(peers map[string]APIPeer) []Peer {
	keys := make([]string, 0, len(peers))
	for k := range peers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]Peer, 0, len(keys))
	for _, k := range keys {
		p := peers[k]
		out = append(out, Peer{
			Address: k, IP: p.IP, Port: p.Port, Client: p.Client, Connection: p.Connection,
			CountryCode: strPtr(p.CountryCode), Flags: p.Flags, FlagsDesc: p.FlagsDesc, Progress: p.Progress,
			DLSpeed: p.DLSpeed, UPSpeed: p.UPSpeed, Downloaded: p.Downloaded, Uploaded: p.Uploaded,
			Relevance: p.Relevance, Contribution: p.Contribution,
		})
	}
	return out
}

// TorrentPieces is the output of `torrent pieces`.
type TorrentPieces struct {
	Hash         string    `json:"hash"`
	Name         string    `json:"name"`
	PiecesNum    int       `json:"pieces_num"`
	Have         int       `json:"have" desc:"Pieces downloaded and verified."`
	Downloading  int       `json:"downloading" desc:"Pieces being downloaded right now."`
	Missing      int       `json:"missing" desc:"Pieces not downloaded yet."`
	States       *[]string `json:"states" desc:"With --states: one of missing, downloading, have per piece. null otherwise."`
	Hashes       *[]string `json:"hashes" desc:"With --hashes: the hash of each piece. null otherwise."`
	Availability *[]int    `json:"availability" desc:"With --availability: how many connected peers have each piece. null otherwise."`
}

// MetadataFile is one file listed in torrent metadata.
type MetadataFile struct {
	Path string `json:"path"`
	Size int64  `json:"size" desc:"Bytes."`
}

// MetadataTracker is one tracker listed in torrent metadata.
type MetadataTracker struct {
	URL  string `json:"url"`
	Tier int    `json:"tier"`
}

// TorrentMetadata describes a torrent that has not necessarily been added.
type TorrentMetadata struct {
	Status     string            `json:"status" enum:"ready,pending" desc:"pending: qBittorrent is still fetching the metadata; only the hashes are known."`
	Hash       string            `json:"hash"`
	InfohashV1 *string           `json:"infohash_v1"`
	InfohashV2 *string           `json:"infohash_v2"`
	Name       *string           `json:"name"`
	TotalSize  *int64            `json:"total_size" desc:"Bytes."`
	PieceSize  *int64            `json:"piece_size" desc:"Bytes."`
	PiecesNum  *int              `json:"pieces_num"`
	Private    *bool             `json:"private"`
	Files      []MetadataFile    `json:"files"`
	Trackers   []MetadataTracker `json:"trackers"`
	WebSeeds   []string          `json:"webseeds"`
	CreatedBy  *string           `json:"created_by"`
	CreatedAt  *time.Time        `json:"created_at"`
	Comment    *string           `json:"comment"`
}

// MetadataResult is the output of `torrent metadata fetch` and `parse`.
type MetadataResult struct {
	Count    int               `json:"count"`
	Torrents []TorrentMetadata `json:"torrents"`
}

// APIMetadata mirrors the torrent info object of the metadata endpoints.
type APIMetadata struct {
	Hash       string `json:"hash"`
	InfohashV1 string `json:"infohash_v1"`
	InfohashV2 string `json:"infohash_v2"`
	Info       *struct {
		Files []struct {
			Path   string `json:"path"`
			Length int64  `json:"length"`
		} `json:"files"`
		Length      int64  `json:"length"`
		Name        string `json:"name"`
		PieceLength int64  `json:"piece_length"`
		PiecesNum   int    `json:"pieces_num"`
		Private     bool   `json:"private"`
	} `json:"info"`
	Trackers []struct {
		URL  string `json:"url"`
		Tier int    `json:"tier"`
	} `json:"trackers"`
	WebSeeds     []string `json:"webseeds"`
	CreatedBy    string   `json:"created_by"`
	CreationDate int64    `json:"creation_date"`
	Comment      string   `json:"comment"`
}

// MetadataFromAPI converts a metadata object.
func MetadataFromAPI(m APIMetadata) TorrentMetadata {
	out := TorrentMetadata{
		Status: "pending", Hash: m.Hash, InfohashV1: strPtr(m.InfohashV1), InfohashV2: strPtr(m.InfohashV2),
		Files: []MetadataFile{}, Trackers: []MetadataTracker{}, WebSeeds: []string{},
	}
	if m.Info == nil {
		return out
	}
	out.Status = "ready"
	out.Name = strPtr(m.Info.Name)
	size, piece, num, private := m.Info.Length, m.Info.PieceLength, m.Info.PiecesNum, m.Info.Private
	out.TotalSize, out.PieceSize, out.PiecesNum, out.Private = &size, &piece, &num, &private
	for _, f := range m.Info.Files {
		out.Files = append(out.Files, MetadataFile{Path: f.Path, Size: f.Length})
	}
	for _, t := range m.Trackers {
		out.Trackers = append(out.Trackers, MetadataTracker{URL: t.URL, Tier: t.Tier})
	}
	if m.WebSeeds != nil {
		out.WebSeeds = m.WebSeeds
	}
	out.CreatedBy = strPtr(m.CreatedBy)
	out.CreatedAt = timePtr(m.CreationDate)
	out.Comment = strPtr(m.Comment)
	return out
}

// SSLParameters is the output of `torrent ssl get`.
type SSLParameters struct {
	Hash        string  `json:"hash"`
	Certificate *string `json:"certificate" desc:"PEM certificate; null when none is set."`
	PrivateKey  *string `json:"private_key" desc:"\"<redacted>\" unless --show-secrets is given; null when none is set."`
	DHParams    *string `json:"dh_params" desc:"PEM Diffie-Hellman parameters; null when none are set."`
}
