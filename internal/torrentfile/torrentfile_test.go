package torrentfile

import (
	"strings"
	"testing"
)

func TestBuildAndParseRoundTrip(t *testing.T) {
	data, err := Build("hello.txt", []File{{Path: []string{"hello.txt"}, Data: []byte("hello world")}}, 16384, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	info, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "hello.txt" {
		t.Errorf("name = %q", info.Name)
	}
	if len(info.V1) != 40 || info.ID != info.V1 || info.V2 != "" {
		t.Errorf("unexpected hashes: %+v", info.Hashes)
	}
	// The hash must depend only on the info dictionary.
	withTracker, _ := Build("hello.txt", []File{{Path: []string{"hello.txt"}, Data: []byte("hello world")}}, 16384, []string{"http://tracker.invalid/announce"}, false)
	info2, err := Parse(withTracker)
	if err != nil {
		t.Fatal(err)
	}
	if info2.V1 != info.V1 {
		t.Errorf("adding a tracker changed the info hash: %s vs %s", info2.V1, info.V1)
	}
	private, _ := Build("hello.txt", []File{{Path: []string{"hello.txt"}, Data: []byte("hello world")}}, 16384, nil, true)
	info3, _ := Parse(private)
	if info3.V1 == info.V1 {
		t.Error("the private flag is part of the info dictionary and must change the hash")
	}
}

func TestParseKnownVector(t *testing.T) {
	// info = d6:lengthi3e4:name1:a12:piece lengthi16384e6:pieces20:<sha1("abc")>e
	// The expected value is sha1 of exactly those bytes, computed
	// independently with `printf ... | sha1sum`.
	pieces := "\xa9\x99\x3e\x36\x47\x06\x81\x6a\xba\x3e\x25\x71\x78\x50\xc2\x6c\x9c\xd0\xd8\x9d"
	info := "d6:lengthi3e4:name1:a12:piece lengthi16384e6:pieces20:" + pieces + "e"
	got, err := Parse([]byte("d4:info" + info + "e"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "5c941662d614a9b492f518272cf4f16841292225"
	if got.V1 != want {
		t.Fatalf("info hash = %s, want %s", got.V1, want)
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	for _, in := range []string{"", "hello", "d4:infoe", "i42e", "d4:info5:abcdee", "d3:foo"} {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", in)
		}
	}
}

func TestParseMagnet(t *testing.T) {
	cases := []struct {
		link, id, v1, v2, name string
	}{
		{"magnet:?xt=urn:btih:8C212779B4ABDE7C6BC608063A0D008B7E40CE32&dn=debian", "8c212779b4abde7c6bc608063a0d008b7e40ce32", "8c212779b4abde7c6bc608063a0d008b7e40ce32", "", "debian"},
		// Base32 form of the same hash.
		{"magnet:?xt=urn:btih:RQQSO6NUVPPHY26GBADDUDIARN7EBTRS", "8c212779b4abde7c6bc608063a0d008b7e40ce32", "8c212779b4abde7c6bc608063a0d008b7e40ce32", "", ""},
		{"magnet:?xt=urn:btmh:1220" + strings.Repeat("ab", 32), strings.Repeat("ab", 20), "", strings.Repeat("ab", 32), ""},
		{"magnet:?xt=urn:btih:8c212779b4abde7c6bc608063a0d008b7e40ce32&xt=urn:btmh:1220" + strings.Repeat("cd", 32), "8c212779b4abde7c6bc608063a0d008b7e40ce32", "8c212779b4abde7c6bc608063a0d008b7e40ce32", strings.Repeat("cd", 32), ""},
	}
	for _, c := range cases {
		got, err := ParseMagnet(c.link)
		if err != nil {
			t.Errorf("ParseMagnet(%q): %v", c.link, err)
			continue
		}
		if got.ID != c.id || got.V1 != c.v1 || got.V2 != c.v2 || got.Name != c.name {
			t.Errorf("ParseMagnet(%q) = %+v", c.link, got)
		}
	}
	for _, bad := range []string{"http://example.com/a.torrent", "magnet:?dn=nohash", "magnet:?xt=urn:btih:zz"} {
		if _, err := ParseMagnet(bad); err == nil {
			t.Errorf("ParseMagnet(%q) succeeded, want error", bad)
		}
	}
}
