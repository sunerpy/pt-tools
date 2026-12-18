package v2

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewNexusPHPDriver(t *testing.T) {
	config := NexusPHPDriverConfig{
		BaseURL: "https://example.com",
		Cookie:  "test-cookie",
	}

	driver := NewNexusPHPDriver(config)

	assert.Equal(t, "https://example.com", driver.BaseURL)
	assert.Equal(t, "test-cookie", driver.Cookie)
	assert.NotNil(t, driver.httpClient)
	assert.NotEmpty(t, driver.userAgent)
}

func TestNewNexusPHPDriver_CustomSelectors(t *testing.T) {
	customSelectors := &SiteSelectors{
		TableRows: "table.custom > tr",
		Title:     "td.title a",
	}

	config := NexusPHPDriverConfig{
		BaseURL:   "https://example.com",
		Cookie:    "test-cookie",
		Selectors: customSelectors,
	}

	driver := NewNexusPHPDriver(config)

	assert.Equal(t, "table.custom > tr", driver.Selectors.TableRows)
	assert.Equal(t, "td.title a", driver.Selectors.Title)
}

func TestNexusPHPDriver_PrepareSearch(t *testing.T) {
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: "https://example.com",
		Cookie:  "test-cookie",
	})

	tests := []struct {
		name     string
		query    SearchQuery
		wantPath string
		wantKey  string
		wantVal  string
	}{
		{
			name:     "keyword search",
			query:    SearchQuery{Keyword: "test movie"},
			wantPath: "/torrents.php",
			wantKey:  "search",
			wantVal:  "test movie",
		},
		{
			name:     "free only",
			query:    SearchQuery{FreeOnly: true},
			wantPath: "/torrents.php",
			wantKey:  "spstate",
			wantVal:  "2",
		},
		{
			name:     "with category",
			query:    SearchQuery{Category: "401"},
			wantPath: "/torrents.php",
			wantKey:  "cat",
			wantVal:  "401",
		},
		{
			name:     "with page",
			query:    SearchQuery{Page: 2},
			wantPath: "/torrents.php",
			wantKey:  "page",
			wantVal:  "1", // 0-indexed
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := driver.PrepareSearch(tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.wantPath, req.Path)
			assert.Equal(t, "GET", req.Method)
			if tt.wantKey != "" {
				assert.Equal(t, tt.wantVal, req.Params.Get(tt.wantKey))
			}
		})
	}
}

func TestNexusPHPDriver_Execute(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify headers
		assert.Contains(t, r.Header.Get("Cookie"), "test-cookie")
		assert.NotEmpty(t, r.Header.Get("User-Agent"))

		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<html><body><table class="torrents"><tbody><tr><td>Header</td></tr></tbody></table></body></html>`))
	}))
	defer server.Close()

	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: server.URL,
		Cookie:  "test-cookie",
	})

	req := NexusPHPRequest{
		Path:   "/torrents.php",
		Method: "GET",
	}

	res, err := driver.Execute(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.NotNil(t, res.Document)
}

func TestNexusPHPDriver_Execute_AuthError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: server.URL,
		Cookie:  "invalid-cookie",
	})

	req := NexusPHPRequest{Path: "/torrents.php", Method: "GET"}
	_, err := driver.Execute(context.Background(), req)
	assert.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestNexusPHPDriver_ParseSearch(t *testing.T) {
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: "https://example.com",
		Cookie:  "test-cookie",
	})

	// Sample HTML response
	html := `
	<html>
	<body>
	<table class="torrents">
		<tbody>
			<tr><td>Header</td></tr>
			<tr>
				<td><img alt="Movie" /></td>
				<td><a href="details.php?id=12345">Test Movie 2024</a></td>
				<td></td>
				<td><span>2024-01-01</span></td>
				<td>1.5 GB</td>
				<td>100</td>
				<td>10</td>
				<td>500</td>
			</tr>
		</tbody>
	</table>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(html))
	}))
	defer server.Close()

	driver.BaseURL = server.URL

	req := NexusPHPRequest{Path: "/torrents.php", Method: "GET"}
	res, err := driver.Execute(context.Background(), req)
	require.NoError(t, err)

	items, err := driver.ParseSearch(res)
	require.NoError(t, err)
	require.Len(t, items, 1)

	assert.Equal(t, "12345", items[0].ID)
	assert.Equal(t, "Test Movie 2024", items[0].Title)
}

func TestNexusPHPDriver_ParseSearch_UploadTimeZone(t *testing.T) {
	for _, tt := range []struct {
		name   string
		offset string
		span   string
		want   time.Time
	}{
		{
			name:   "PTerClub local title",
			offset: "+0800",
			span:   `<span title="2026-12-05 19:16:00">1 minute ago</span>`,
			want:   time.Date(2026, 12, 5, 11, 16, 0, 0, time.UTC),
		},
		{
			name:   "explicit offset",
			offset: "+0800",
			span:   `<span title="2026-12-05T19:16:00-05:00">1 minute ago</span>`,
			want:   time.Date(2026, 12, 6, 0, 16, 0, 0, time.UTC),
		},
		{
			name:   "text fallback with site offset",
			offset: "+0530",
			span:   `<span title="unknown">2026-12-05 19:16</span>`,
			want:   time.Date(2026, 12, 5, 13, 46, 0, 0, time.UTC),
		},
		{
			name: "default to Beijing time",
			span: `<span>2026-12-05 19:16</span>`,
			want: time.Date(2026, 12, 5, 11, 16, 0, 0, time.UTC),
		},
		{
			name:   "site explicitly uses UTC",
			offset: "+0000",
			span:   `<span>2026-12-05 19:16</span>`,
			want:   time.Date(2026, 12, 5, 19, 16, 0, 0, time.UTC),
		},
		{
			name:   "invalid site offset",
			offset: "invalid",
			span:   `<span>2026-12-05 19:16</span>`,
			want:   time.Date(2026, 12, 5, 11, 16, 0, 0, time.UTC),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			driver := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://example.org"})
			if tt.offset != "" {
				driver.SetSiteDefinition(&SiteDefinition{TimezoneOffset: tt.offset})
			}
			html := `<table class="torrents"><tbody><tr><td>Header</td></tr>
				<tr><td></td><td><a href="details.php?id=123">Test movie</a></td><td></td>
				<td>` + tt.span + `</td><td>1 GB</td><td>1</td><td>0</td><td>0</td></tr>
				</tbody></table>`
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
			require.NoError(t, err)
			items, err := driver.ParseSearch(NexusPHPResponse{Document: doc})
			require.NoError(t, err)
			require.Len(t, items, 1)
			assert.Equal(t, tt.want.Unix(), items[0].UploadedAt)
		})
	}
}

func TestNexusPHPDriver_ParseSearch_SubtitleExtraction(t *testing.T) {
	tests := []struct {
		name      string
		html      string
		configure func(*SiteSelectors)
		want      string
	}{
		{
			name: "structured HTML and regex extracts bare text node",
			html: `<table class="torrents"><tbody><tr class="torrent-row"><td class="embedded browse_td_name_cell">
				<a href="details.php?id=2781170"><b>惊变28年</b></a><img class="tag imdb_10548174"><br />
				28 Years Later 2025 BluRay 1080p x265 10bit DDP7.1 MNHD-FRDS<b>[<div class="famfamfam-silk cup"></div>]</b>
			</td></tr></tbody></table>`,
			configure: func(s *SiteSelectors) {
				s.SubtitleSelector = &FieldSelector{
					Selector: []string{"td.embedded.browse_td_name_cell"},
					Attr:     "html",
					Filters: []Filter{{
						Name: "regex",
						Args: []any{`(?s)<br\s*/?>\s*([^<]+?)\s*<b>\[`},
					}},
				}
			},
			want: "28 Years Later 2025 BluRay 1080p x265 10bit DDP7.1 MNHD-FRDS",
		},
		{
			name: "legacy string selector is unchanged",
			html: `<table class="torrents"><tbody><tr class="torrent-row"><td>
				<a href="details.php?id=12345">Test Movie</a><span class="subtitle">Legacy Subtitle</span>
			</td></tr></tbody></table>`,
			configure: func(s *SiteSelectors) {
				s.Subtitle = ".subtitle"
			},
			want: "Legacy Subtitle",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selectors := SiteSelectors{
				TableRows: ".torrent-row",
				Title:     "a[href*='details.php']",
			}
			tt.configure(&selectors)
			driver := NewNexusPHPDriver(NexusPHPDriverConfig{
				BaseURL:   "https://example.com",
				Selectors: &selectors,
			})
			doc := mustDoc(t, tt.html)

			items, err := driver.ParseSearch(NexusPHPResponse{Document: doc})
			require.NoError(t, err)
			require.Len(t, items, 1)
			assert.Equal(t, tt.want, items[0].Subtitle)
		})
	}
}

// 旧版 NexusPHP（葡萄 pt.sjtu.edu.cn）默认用种子行的底色标促销：class 写在列表那一行的 <tr> 上（free_bg、d30down_bg），
// 行里既没有图标也没有文字。DiscountIcon 写了 tr 的选择器时认这一行自己的 class；行里有图标、文字时照旧按行里的认。
func TestNexusPHPDriver_ParseSearch_DiscountFromRowClass(t *testing.T) {
	row := func(attrs, id, extra string) string {
		return `<tr` + attrs + `><td class="rowfollow"><table class="torrentname"><tr><td class="embedded">` +
			`<a href="details.php?id=` + id + `&amp;hit=1"><b>Demo ` + id + `</b></a>` + extra + `</td></tr></table></td></tr>`
	}
	html := `<table class="torrents"><tbody><tr><td class="colhead">标题</td></tr>` +
		row(` class='free_bg'`, "1", "") +
		row(` class='d30down_bg'`, "2", "") +
		row("", "3", ` <b>[<font class='d30down'>30%</font>]</b>`) +
		row(` class='other_bg'`, "4", "") +
		row("", "5", "") +
		`</tbody></table>`
	selectors := SiteSelectors{
		TableRows:       "table.torrents > tbody > tr:has(table.torrentname)",
		Title:           "table.torrentname a[href*='details.php']",
		TitleLink:       "table.torrentname a[href*='details.php']",
		DiscountIcon:    "tr.free_bg, tr.d30down_bg, table.torrentname font.free, table.torrentname font.d30down",
		DiscountMapping: map[string]DiscountLevel{"free": DiscountFree, "d30down": DiscountPercent30},
	}
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://example.com", Selectors: &selectors})
	items, err := driver.ParseSearch(NexusPHPResponse{Document: mustDoc(t, html)})
	require.NoError(t, err)
	require.Len(t, items, 5, "表头不算种子")
	assert.Equal(t, DiscountFree, items[0].DiscountLevel, "行的 class 是 free_bg")
	assert.Equal(t, DiscountPercent30, items[1].DiscountLevel, "行的 class 是 d30down_bg")
	assert.Equal(t, DiscountPercent30, items[2].DiscountLevel, "行里的文字 [30%]")
	assert.Equal(t, DiscountNone, items[3].DiscountLevel, "选择器里没写的行 class 不算优惠")
	assert.Equal(t, DiscountNone, items[4].DiscountLevel)

	// 默认的选择器只认行里的图标：行的底色（CHDBits 用它标置顶级别）照旧不算优惠
	plain := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://example.com", Selectors: &SiteSelectors{
		TableRows:    selectors.TableRows,
		Title:        selectors.Title,
		TitleLink:    selectors.TitleLink,
		DiscountIcon: DefaultNexusPHPSelectors().DiscountIcon,
	}})
	items, err = plain.ParseSearch(NexusPHPResponse{Document: mustDoc(t, html)})
	require.NoError(t, err)
	require.Len(t, items, 5)
	for _, it := range items {
		assert.Equal(t, DiscountNone, it.DiscountLevel, it.ID)
	}
}

// 上游 NexusPHP 的种子列表把太长的标题截短，只留前面的字再加「..」，完整的标题在链接的 title 里（include/functions.php 的
// torrenttable）。葡萄的列表就是这样，超过 70 个字的标题只显示前 68 个字。看到的文字以「..」结尾、title 以去掉「..」的文字开头时用 title。
func TestNexusPHPDriver_ParseSearch_TruncatedTitle(t *testing.T) {
	tests := []struct {
		name string
		link string
		want string
	}{
		{
			name: "截短的标题用 title",
			link: `<a title="[示例] Demo Show S01 2026 1080p WEB-DL H264 AAC-DEMO" href="details.php?id=1&amp;hit=1"><b>[示例] Demo Show S01 2026 1080p..</b></a>`,
			want: "[示例] Demo Show S01 2026 1080p WEB-DL H264 AAC-DEMO",
		},
		{
			name: "没截短的照旧",
			link: `<a title="Demo Movie 2026 1080p" href="details.php?id=1&amp;hit=1"><b>Demo Movie 2026</b></a>`,
			want: "Demo Movie 2026",
		},
		{
			name: "title 不是完整标题时照旧",
			link: `<a title="点击查看详情" href="details.php?id=1&amp;hit=1"><b>Demo Show S01..</b></a>`,
			want: "Demo Show S01..",
		},
		{
			name: "没有 title 时照旧",
			link: `<a href="details.php?id=1&amp;hit=1"><b>Demo Show S01..</b></a>`,
			want: "Demo Show S01..",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			html := `<table class="torrents"><tbody><tr><td class="rowfollow"><table class="torrentname"><tr><td class="embedded">` +
				tt.link + `</td></tr></table></td></tr></tbody></table>`
			driver := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://example.com", Selectors: &SiteSelectors{
				TableRows: "table.torrents > tbody > tr:has(table.torrentname)",
				Title:     "table.torrentname a[href*='details.php']",
				TitleLink: "table.torrentname a[href*='details.php']",
			}})
			items, err := driver.ParseSearch(NexusPHPResponse{Document: mustDoc(t, html)})
			require.NoError(t, err)
			require.Len(t, items, 1)
			assert.Equal(t, "1", items[0].ID)
			assert.Equal(t, tt.want, items[0].Title)
		})
	}
}

func TestNexusPHPDriver_ParseSearch_DiscountEndTimeFromOnmouseover(t *testing.T) {
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: "https://hdsky.me",
		Cookie:  "test-cookie",
	})

	html := `
	<html>
	<body>
	<table class="torrents">
		<tbody>
			<tr><td>Header</td></tr>
			<tr>
				<td><img alt="Movie" /></td>
				<td>
					<a href="details.php?id=12345">Test Free Movie</a>
					<img class="pro_free" src="pic/trans.gif" alt="Free" onmouseover="domTT_activate(this, event, 'content', '&lt;b&gt;&lt;font class=&quot;free&quot;&gt;免费&lt;/font&gt;&lt;/b&gt;优惠剩余时间：&lt;b&gt;&lt;span title=&quot;2026-01-20 15:30:00&quot;&gt;2天3时&lt;/span&gt;&lt;/b&gt;', 'trail', false)" />
				</td>
				<td></td>
				<td><span>2024-01-01</span></td>
				<td>2.5 GB</td>
				<td>50</td>
				<td>5</td>
				<td>200</td>
			</tr>
		</tbody>
	</table>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(html))
	}))
	defer server.Close()

	driver.BaseURL = server.URL

	req := NexusPHPRequest{Path: "/torrents.php", Method: "GET"}
	res, err := driver.Execute(context.Background(), req)
	require.NoError(t, err)

	items, err := driver.ParseSearch(res)
	require.NoError(t, err)
	require.Len(t, items, 1)

	assert.Equal(t, "12345", items[0].ID)
	assert.Equal(t, "Test Free Movie", items[0].Title)
	assert.Equal(t, DiscountFree, items[0].DiscountLevel)
	assert.False(t, items[0].DiscountEndTime.IsZero(), "DiscountEndTime should be parsed from onmouseover")
	assert.Equal(t, 2026, items[0].DiscountEndTime.Year())
	assert.Equal(t, 1, int(items[0].DiscountEndTime.Month()))
	assert.Equal(t, 20, items[0].DiscountEndTime.Day())
	assert.Equal(t, 15, items[0].DiscountEndTime.Hour())
	assert.Equal(t, 30, items[0].DiscountEndTime.Minute())
}

func TestNexusPHPDriver_PrepareDetail(t *testing.T) {
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: "https://example.com",
		Cookie:  "test-cookie",
	})

	req, err := driver.PrepareDetail("12345")
	require.NoError(t, err)
	assert.Equal(t, "/details.php", req.Path)
	assert.Equal(t, "12345", req.Params.Get("id"))
	assert.Equal(t, "1", req.Params.Get("hit"))
}

func TestNexusPHPDriver_ParseDetail(t *testing.T) {
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: "https://hdsky.me",
		Cookie:  "test-cookie",
	})

	// Sample HDSky detail page HTML
	html := `
	<html>
	<body>
	<table width="98%" cellspacing="0" cellpadding="5">
		<tr>
			<td class="rowhead">下载</td>
			<td class="rowfollow" align="left">
				<form class="index" style="display:inline" action="https://hdsky.me/download.php?id=164895&t=1768127842&sign=25f38b6c3192f55212409d63728954f5" method="POST">
					<input type="submit" value="[HDSky].Test.torrent" class="a" style="font-weight:bold">
				</form>
			</td>
		</tr>
		<tr>
			<td class="rowhead" valign="top">下载链接</td>
			<td class="rowfollow" align="left" valign="top">
				<a href="https://hdsky.me/download.php?id=164895&passkey=6e09ad8772d3f2d04fab9476cebe2190&sign=b2f34df2e7ef00407d120d5ccbcd60bf">https://hdsky.me/download.php?id=164895&passkey=...</a>
			</td>
		</tr>
		<tr>
			<td class="rowhead nowrap" valign="top" align="right">副标题</td>
			<td class="rowfollow" valign="top" align="left">这是一个测试副标题</td>
		</tr>
		<tr>
			<td class="rowhead nowrap" valign="top" align="right">种子文件</td>
			<td class="rowfollow" valign="top" align="left">
				<table>
					<tr>
						<td class="no_border_wide">
							<b>Hash码:</b>
							&nbsp;303a850dedc19e60bd7cc814f60e0e28d7f2c202
						</td>
					</tr>
				</table>
			</td>
		</tr>
	</table>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(html))
	}))
	defer server.Close()

	driver.BaseURL = server.URL

	req := NexusPHPRequest{Path: "/details.php", Method: "GET"}
	res, err := driver.Execute(context.Background(), req)
	require.NoError(t, err)

	detail, err := driver.ParseDetail(res)
	require.NoError(t, err)

	// Should find the download link from "下载链接" row
	assert.Contains(t, detail.DownloadURL, "download.php")
	assert.Contains(t, detail.DownloadURL, "passkey=")
	assert.Equal(t, "这是一个测试副标题", detail.Subtitle)
	assert.Equal(t, "303a850dedc19e60bd7cc814f60e0e28d7f2c202", detail.InfoHash)
}

func TestNexusPHPDriver_ParseDetail_FormAction(t *testing.T) {
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: "https://example.com",
		Cookie:  "test-cookie",
	})

	// HTML with form action but no direct link
	html := `
	<html>
	<body>
	<table width="98%" cellspacing="0" cellpadding="5">
		<tr>
			<td class="rowhead">下载</td>
			<td class="rowfollow">
				<form action="https://example.com/download.php?id=12345&t=123&sign=abc" method="POST">
					<input type="submit" value="Download">
				</form>
			</td>
		</tr>
	</table>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(html))
	}))
	defer server.Close()

	driver.BaseURL = server.URL

	req := NexusPHPRequest{Path: "/details.php", Method: "GET"}
	res, err := driver.Execute(context.Background(), req)
	require.NoError(t, err)

	detail, err := driver.ParseDetail(res)
	require.NoError(t, err)

	assert.Contains(t, detail.DownloadURL, "download.php")
	assert.Contains(t, detail.DownloadURL, "id=12345")
}

func TestNexusPHPDriver_PrepareUserInfo(t *testing.T) {
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: "https://example.com",
		Cookie:  "test-cookie",
	})

	req, err := driver.PrepareUserInfo()
	require.NoError(t, err)
	assert.Equal(t, "/index.php", req.Path)
	assert.Equal(t, "GET", req.Method)
}

func TestNexusPHPDriver_PrepareDownload(t *testing.T) {
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: "https://example.com",
		Cookie:  "test-cookie",
	})

	req, err := driver.PrepareDownload("12345")
	require.NoError(t, err)
	// PrepareDownload now requests the detail page first to get the passkey download URL
	assert.Equal(t, "/details.php", req.Path)
	assert.Equal(t, "12345", req.Params.Get("id"))
	assert.Equal(t, "1", req.Params.Get("hit"))
}

func TestExtractTorrentID(t *testing.T) {
	tests := []struct {
		href     string
		expected string
	}{
		{"details.php?id=12345", "12345"},
		{"details.php?id=12345&hit=1", "12345"},
		{"/details.php?id=99999", "99999"},
		{"invalid", ""},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.href, func(t *testing.T) {
			assert.Equal(t, tt.expected, extractTorrentID(tt.href))
		})
	}
}

func TestParseSize(t *testing.T) {
	tests := []struct {
		input    string
		expected int64
	}{
		{"1 KB", 1024},
		{"1KB", 1024},
		{"1.5 KB", 1536},
		{"1 MB", 1024 * 1024},
		{"1.5 GB", int64(1.5 * 1024 * 1024 * 1024)},
		{"1 TB", 1024 * 1024 * 1024 * 1024},
		{"100 B", 100},
		// 数字与单位之间是 &nbsp;（解析后是 U+00A0）：HDWinG 的种子列表写成「23.47&nbsp;GB」，以前单位读不到、按字节算
		{"1.5\u00a0GB", int64(1.5 * 1024 * 1024 * 1024)},
		{"512\u00a0MB", 512 * 1024 * 1024},
		{"2\u3000TiB", 2 * 1024 * 1024 * 1024 * 1024},
		{"invalid", 0},
		{"", 0},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.expected, parseSize(tt.input))
		})
	}
}

func TestParseRatio(t *testing.T) {
	tests := []struct {
		input    string
		expected float64
	}{
		{"1.5", 1.5},
		{"0.5", 0.5},
		{"inf", InfiniteRatio},
		{"Inf.", InfiniteRatio},
		{"∞", InfiniteRatio},
		{"无限", InfiniteRatio},
		{"無限", InfiniteRatio},
		{"---", 0},
		{"invalid", 0},
		{"", 0},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.expected, parseRatio(tt.input))
		})
	}
}

func TestDefaultNexusPHPSelectors(t *testing.T) {
	selectors := DefaultNexusPHPSelectors()

	assert.NotEmpty(t, selectors.TableRows)
	assert.NotEmpty(t, selectors.Title)
	assert.NotEmpty(t, selectors.TitleLink)
	assert.NotEmpty(t, selectors.Size)
	assert.NotEmpty(t, selectors.Seeders)
	assert.NotEmpty(t, selectors.Leechers)
}

func TestNexusPHPDriver_PrepareUserSeedingPage(t *testing.T) {
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: "https://example.com",
		Cookie:  "test-cookie",
	})

	req, err := driver.PrepareUserSeedingPage("12345", "seeding")
	require.NoError(t, err)
	assert.Equal(t, "/getusertorrentlistajax.php", req.Path)
	assert.Equal(t, "12345", req.Params.Get("userid"))
	assert.Equal(t, "seeding", req.Params.Get("type"))
}

func TestNexusPHPDriver_ParseSeedingStatus_Method1_DirectSummary(t *testing.T) {
	// Test Method 1: Direct summary parsing (e.g., "10 | 100 GB")
	html := `
	<html>
	<body>
	<div>
		<div>10 | 100 GB</div>
	</div>
	<table>
		<tr><th>Name</th><th>Size</th></tr>
		<tr><td>Torrent 1</td><td>10 GB</td></tr>
	</table>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(html))
	}))
	defer server.Close()

	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: server.URL,
		Cookie:  "test-cookie",
	})

	req := NexusPHPRequest{Path: "/getusertorrentlistajax.php", Method: "GET"}
	res, err := driver.Execute(context.Background(), req)
	require.NoError(t, err)

	seeding, seedingSize, err := driver.ParseSeedingStatus(res)
	require.NoError(t, err)
	assert.Equal(t, 10, seeding)
	assert.Equal(t, int64(100*1024*1024*1024), seedingSize) // 100 GB in bytes
}

func TestNexusPHPDriver_ParseSeedingStatus_Method2_TableAccumulation(t *testing.T) {
	// Test Method 2: Table accumulation (fallback when no summary)
	html := `
	<html>
	<body>
	<table>
		<tr><th>Name</th><th>Category</th><th>Size</th><th>Seeders</th></tr>
		<tr><td>Torrent 1</td><td>Movie</td><td>10 GB</td><td>5</td></tr>
		<tr><td>Torrent 2</td><td>TV</td><td>20 GB</td><td>3</td></tr>
		<tr><td>Torrent 3</td><td>Music</td><td>5.5 GB</td><td>10</td></tr>
	</table>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(html))
	}))
	defer server.Close()

	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: server.URL,
		Cookie:  "test-cookie",
	})

	req := NexusPHPRequest{Path: "/getusertorrentlistajax.php", Method: "GET"}
	res, err := driver.Execute(context.Background(), req)
	require.NoError(t, err)

	seeding, seedingSize, err := driver.ParseSeedingStatus(res)
	require.NoError(t, err)
	assert.Equal(t, 3, seeding) // 3 torrent rows

	// Expected: 10 GB + 20 GB + 5.5 GB = 35.5 GB
	expectedSize := int64(10*1024*1024*1024) + int64(20*1024*1024*1024) + int64(5.5*1024*1024*1024)
	assert.Equal(t, expectedSize, seedingSize)
}

func TestNexusPHPDriver_ParseSeedingStatus_EmptyTable(t *testing.T) {
	// Test with no table data
	html := `
	<html>
	<body>
	<div>No torrents found</div>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(html))
	}))
	defer server.Close()

	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: server.URL,
		Cookie:  "test-cookie",
	})

	req := NexusPHPRequest{Path: "/getusertorrentlistajax.php", Method: "GET"}
	res, err := driver.Execute(context.Background(), req)
	require.NoError(t, err)

	seeding, seedingSize, err := driver.ParseSeedingStatus(res)
	require.NoError(t, err)
	assert.Equal(t, 0, seeding)
	assert.Equal(t, int64(0), seedingSize)
}

func TestNexusPHPDriver_ParseSeedingStatus_AutoDetectSizeColumn(t *testing.T) {
	// Test auto-detection of size column with different column order
	html := `
	<html>
	<body>
	<table>
		<tr><th>Name</th><th>Seeders</th><th>Leechers</th><th>Size</th><th>Time</th></tr>
		<tr><td>Movie A</td><td>10</td><td>2</td><td>4.5 GB</td><td>2024-01-01</td></tr>
		<tr><td>Movie B</td><td>5</td><td>1</td><td>2.5 GB</td><td>2024-01-02</td></tr>
	</table>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(html))
	}))
	defer server.Close()

	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: server.URL,
		Cookie:  "test-cookie",
	})

	req := NexusPHPRequest{Path: "/getusertorrentlistajax.php", Method: "GET"}
	res, err := driver.Execute(context.Background(), req)
	require.NoError(t, err)

	seeding, seedingSize, err := driver.ParseSeedingStatus(res)
	require.NoError(t, err)
	assert.Equal(t, 2, seeding)

	// Expected: 4.5 GB + 2.5 GB = 7 GB
	expectedSize := int64(4.5*1024*1024*1024) + int64(2.5*1024*1024*1024)
	assert.Equal(t, expectedSize, seedingSize)
}

func TestNexusPHPDriver_ParseSeedingStatus_SpringSundayFormat(t *testing.T) {
	// Test SpringSunday format: "<b>94</b>条记录，共计<b>2.756 TB</b>"
	html := `<b>94</b>条记录，共计<b>2.756 TB</b>。其中官种<b>46</b>个，共计<b>1.726 TB</b>。当前做种积分为<b>66.90</b>/小时<br /><table border="1" cellspacing="0" cellpadding="5" width="800" class="common"><tr class="nowrap"><td class="colhead" align="center">类型</td><td class="colhead" align="center">标题</td><td class="colhead" align="center">大小</td></tr><tr><td>Movie</td><td>Test.Movie.2024</td><td>10 GB</td></tr></table>`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(html))
	}))
	defer server.Close()

	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: server.URL,
		Cookie:  "test-cookie",
	})

	req := NexusPHPRequest{Path: "/getusertorrentlistajax.php", Method: "GET"}
	res, err := driver.Execute(context.Background(), req)
	require.NoError(t, err)

	seeding, seedingSize, err := driver.ParseSeedingStatus(res)
	require.NoError(t, err)
	assert.Equal(t, 94, seeding)

	// Expected: 2.756 TB = 2.756 * 1024^4 bytes
	tb := float64(1024 * 1024 * 1024 * 1024)
	expectedSize := int64(2.756 * tb)
	assert.Equal(t, expectedSize, seedingSize)
}

func TestNexusPHPDriver_Execute_SessionExpired(t *testing.T) {
	// Test login page detection - when server returns a login page instead of actual content
	loginPageHTML := `
	<!DOCTYPE html>
	<html>
	<head>
		<title>SSD :: 登录</title>
	</head>
	<body>
	<div class="login-panel">
		<form id="login-form" method="POST" action="takelogin.php">
			<input type="text" name="username" placeholder="用户名">
			<input type="password" name="password" placeholder="密码">
			<button type="submit">登录</button>
		</form>
	</div>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(loginPageHTML))
	}))
	defer server.Close()

	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: server.URL,
		Cookie:  "expired-cookie",
	})

	req := NexusPHPRequest{Path: "/index.php", Method: "GET"}
	_, err := driver.Execute(context.Background(), req)
	assert.ErrorIs(t, err, ErrSessionExpired)
}

func TestNexusPHPDriver_Execute_SessionExpired_TakeloginForm(t *testing.T) {
	// Test login page detection - only form action contains takelogin
	loginPageHTML := `
	<!DOCTYPE html>
	<html>
	<head>
		<title>Some Site</title>
	</head>
	<body>
	<form method="POST" action="takelogin.php">
		<input type="text" name="username">
		<input type="password" name="password">
	</form>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(loginPageHTML))
	}))
	defer server.Close()

	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: server.URL,
		Cookie:  "expired-cookie",
	})

	req := NexusPHPRequest{Path: "/index.php", Method: "GET"}
	_, err := driver.Execute(context.Background(), req)
	assert.ErrorIs(t, err, ErrSessionExpired)
}

func TestNexusPHPDriver_Execute_NormalPage(t *testing.T) {
	normalPageHTML := `
	<!DOCTYPE html>
	<html>
	<head>
		<title>My Profile</title>
	</head>
	<body>
	<div id="info_block">
		<a href="userdetails.php?id=12345">TestUser</a>
		<span>上传量: 1.5 TB</span>
	</div>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(normalPageHTML))
	}))
	defer server.Close()

	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: server.URL,
		Cookie:  "valid-cookie",
	})

	req := NexusPHPRequest{Path: "/index.php", Method: "GET"}
	res, err := driver.Execute(context.Background(), req)
	assert.NoError(t, err)
	assert.NotNil(t, res.Document)
}

func TestNexusPHPDriver_ParseSearch_DiscountEndTimeFromDOMElement(t *testing.T) {
	// SpringSunday uses a DOM element for discount end time, not onmouseover
	// Selector: "div.torrent-title span[style*='DimGray'] span[title]"
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{
		BaseURL: "https://springsunday.net",
		Cookie:  "test-cookie",
		Selectors: &SiteSelectors{
			TableRows:       "table.torrents > tbody > tr:has(table.torrentname), table.torrents > tr:has(table.torrentname)",
			Title:           "div.torrent-title > a[href*='details.php']",
			TitleLink:       "div.torrent-title > a[href*='details.php']",
			Subtitle:        "div.torrent-smalldescr > span[title]:last-of-type",
			Size:            "td.rowfollow:nth-child(5)",
			Seeders:         "td.rowfollow:nth-child(6)",
			Leechers:        "td.rowfollow:nth-child(7)",
			Snatched:        "td.rowfollow:nth-child(8)",
			DiscountIcon:    "span.torrent-pro-free, span.torrent-pro-2up, span.torrent-pro-50pctdown, span.torrent-pro-30pctdown, span.torrent-pro-2xfree",
			DiscountEndTime: "div.torrent-title span[style*='DimGray'] span[title]",
			DownloadLink:    "a[href*='download.php']",
			Category:        "td.rowfollow:nth-child(1) img[alt]",
			UploadTime:      "td.rowfollow.nowrap span[title]",
		},
	})

	// SpringSunday HTML structure with free torrent and discount end time in DOM element
	html := `
	<html>
	<body>
	<table class="torrents">
		<tbody>
			<tr>
				<td class="rowfollow">
					<img alt="电影" />
				</td>
				<td class="rowfollow">
					<table class="torrentname">
						<tr>
							<td>
								<div class="torrent-title">
									<a href="details.php?id=98765">Test.Movie.2024.BluRay</a>
									<span class="torrent-pro-free">Free</span>
									<span style="color: DimGray;"> (限时: <span title="2026-01-25 18:00:00">6天23时</span>)</span>
								</div>
								<div class="torrent-smalldescr">
									<span title="测试电影副标题">测试电影副标题</span>
								</div>
							</td>
						</tr>
					</table>
				</td>
				<td class="rowfollow"></td>
				<td class="rowfollow nowrap">
					<span title="2026-01-18 12:00:00">1时前</span>
				</td>
				<td class="rowfollow">4.2 GB</td>
				<td class="rowfollow">120</td>
				<td class="rowfollow">10</td>
				<td class="rowfollow">500</td>
			</tr>
		</tbody>
	</table>
	</body>
	</html>
	`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(html))
	}))
	defer server.Close()

	driver.BaseURL = server.URL

	req := NexusPHPRequest{Path: "/torrents.php", Method: "GET"}
	res, err := driver.Execute(context.Background(), req)
	require.NoError(t, err)

	items, err := driver.ParseSearch(res)
	require.NoError(t, err)
	require.Len(t, items, 1)

	assert.Equal(t, "98765", items[0].ID)
	assert.Equal(t, "Test.Movie.2024.BluRay", items[0].Title)
	assert.Equal(t, DiscountFree, items[0].DiscountLevel)
	assert.False(t, items[0].DiscountEndTime.IsZero(), "DiscountEndTime should be parsed from DOM element")
	assert.Equal(t, 2026, items[0].DiscountEndTime.Year())
	assert.Equal(t, 1, int(items[0].DiscountEndTime.Month()))
	assert.Equal(t, 25, items[0].DiscountEndTime.Day())
	assert.Equal(t, 18, items[0].DiscountEndTime.Hour())
	assert.Equal(t, 0, items[0].DiscountEndTime.Minute())
}

func TestParseDiscountEndTimeFromOnmouseover(t *testing.T) {
	tests := []struct {
		name        string
		onmouseover string
		wantYear    int
		wantMonth   int
		wantDay     int
		wantHour    int
		wantMinute  int
		wantSecond  int
		wantZero    bool
		wantErr     bool
	}{
		{
			name:        "HDSky format with HTML entities",
			onmouseover: `domTT_activate(this, event, 'content', '&lt;b&gt;&lt;font class=&quot;free&quot;&gt;免费&lt;/font&gt;&lt;/b&gt;优惠剩余时间：&lt;b&gt;&lt;span title=&quot;2026-01-18 22:37:47&quot;&gt;1时19分&lt;/span&gt;&lt;/b&gt;', 'trail', false)`,
			wantYear:    2026,
			wantMonth:   1,
			wantDay:     18,
			wantHour:    22,
			wantMinute:  37,
			wantSecond:  47,
		},
		{
			name:        "HDSky format with regular quotes",
			onmouseover: `domTT_activate(this, event, 'content', '<b><font class="free">免费</font></b>优惠剩余时间：<b><span title="2026-01-21 08:42:24">2天11时</span></b>', 'trail', false)`,
			wantYear:    2026,
			wantMonth:   1,
			wantDay:     21,
			wantHour:    8,
			wantMinute:  42,
			wantSecond:  24,
		},
		{
			name:        "2xFree format",
			onmouseover: `domTT_activate(this, event, 'content', '&lt;b&gt;&lt;font class=&quot;twoupfree&quot;&gt;2X免费&lt;/font&gt;&lt;/b&gt;优惠剩余时间：&lt;b&gt;&lt;span title=&quot;2026-02-15 00:00:00&quot;&gt;27天&lt;/span&gt;&lt;/b&gt;', 'trail', false)`,
			wantYear:    2026,
			wantMonth:   2,
			wantDay:     15,
			wantHour:    0,
			wantMinute:  0,
			wantSecond:  0,
		},
		{
			name:        "empty string",
			onmouseover: "",
			wantZero:    true,
		},
		{
			name:        "no title attribute",
			onmouseover: `domTT_activate(this, event, 'content', 'some content without title')`,
			wantZero:    true,
		},
		{
			name:        "invalid date format",
			onmouseover: `domTT_activate(this, event, 'content', '&lt;span title=&quot;invalid-date&quot;&gt;')`,
			wantZero:    true,
		},
		{
			// 提示里有时间却解析不了：报告出来，不能悄悄当成没有结束时间
			name:        "out-of-range date",
			onmouseover: `domTT_activate(this, event, 'content', '&lt;span title=&quot;2026-13-40 25:61:00&quot;&gt;')`,
			wantZero:    true,
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := parseDiscountEndTimeFromOnmouseover(tt.onmouseover)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			if tt.wantZero {
				assert.True(t, result.IsZero(), "expected zero time")
			} else {
				assert.False(t, result.IsZero(), "expected non-zero time")
				assert.Equal(t, tt.wantYear, result.Year())
				assert.Equal(t, tt.wantMonth, int(result.Month()))
				assert.Equal(t, tt.wantDay, result.Day())
				assert.Equal(t, tt.wantHour, result.Hour())
				assert.Equal(t, tt.wantMinute, result.Minute())
				assert.Equal(t, tt.wantSecond, result.Second())
			}
		})
	}
}

func TestNexusPHPDriver_Execute_LoginPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body><form action="takelogin.php"></form></body></html>`))
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	_, err := d.Execute(context.Background(), NexusPHPRequest{Path: "/index.php"})
	assert.ErrorIs(t, err, ErrSessionExpired)
}

func TestNexusPHPDriver_Execute_2FA(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><head><title>二次验证</title></head><body><form action="take2fa.php"></form></body></html>`))
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	_, err := d.Execute(context.Background(), NexusPHPRequest{Path: "/index.php"})
	assert.ErrorIs(t, err, Err2FARequired)
}

func TestNexusPHPDriver_Execute_Unauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	_, err := d.Execute(context.Background(), NexusPHPRequest{Path: "/index.php"})
	assert.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestNexusPHPDriver_Execute_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	_, err := d.Execute(context.Background(), NexusPHPRequest{Path: "/index.php"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP 500")
}

func TestNexusPHPDriver_Execute_OK(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "a=1", r.URL.RawQuery)
		_, _ = w.Write([]byte(`<html><body><table class="torrents"></table></body></html>`))
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	params := map[string][]string{"a": {"1"}}
	res, err := d.Execute(context.Background(), NexusPHPRequest{Path: "/torrents.php", Params: params})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.NotNil(t, res.Document)
}

func TestNexusPHPDriver_ParseDownload_LiveFetch(t *testing.T) {
	var torrentHits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "download.php") {
			torrentHits++
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("d8:announce"))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})

	// Build a detail document with a relative download link.
	html := `<html><body><a href="download.php?id=5&passkey=abc">dl</a></body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	require.NoError(t, err)

	data, err := d.ParseDownload(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Equal(t, []byte("d8:announce"), data)
	assert.Equal(t, 1, torrentHits)
}

func TestNexusPHPDriver_ParseDownload_NoURL(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(`<html><body>nothing</body></html>`))
	_, err := d.ParseDownload(NexusPHPResponse{Document: doc})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no download URL")
}

// 详情页里指向外域的绝对链接照常下载，但不能把站点 Cookie 发给外域。
func TestNexusPHPDriver_ParseDownload_AbsoluteURL(t *testing.T) {
	var hits int
	var gotCookie string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		gotCookie = r.Header.Get("Cookie")
		_, _ = w.Write([]byte("d4:info"))
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com", Cookie: "c=1"})
	html := `<html><body><a href="` + server.URL + `/download.php?id=1&hash=xx">dl</a></body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	data, err := d.ParseDownload(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Equal(t, []byte("d4:info"), data)
	assert.Equal(t, 1, hits)
	assert.Empty(t, gotCookie, "外域下载链接不能带站点 Cookie")
}

// 指向站点自己域名的绝对链接照旧附带 Cookie。
func TestNexusPHPDriver_ParseDownload_SameSiteAbsoluteURLKeepsCookie(t *testing.T) {
	var gotCookie string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		_, _ = w.Write([]byte("d4:info"))
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	html := `<html><body><a href="` + server.URL + `/download.php?id=1">dl</a></body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	_, err := d.ParseDownload(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Equal(t, "c=1", gotCookie)
}

func TestNexusPHPDriver_ParseDownload_RejectsNonHTTPScheme(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com", Cookie: "c=1"})
	html := `<html><body><a href="file:///etc/download.php?id=1">dl</a></body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	_, err := d.ParseDownload(NexusPHPResponse{Document: doc})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported download URL scheme")
}

func TestNexusPHPDriver_IsSiteHost(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://pt.example.com", Cookie: "c=1"})
	assert.True(t, d.isSiteHost("pt.example.com"))
	assert.True(t, d.isSiteHost("dl.example.com"), "同一可注册域名下的子域属于本站")
	assert.False(t, d.isSiteHost("example.com.evil.net"))
	assert.False(t, d.isSiteHost("evil.com"))
	assert.False(t, d.isSiteHost("mirror.example.net"))

	d.siteDefinition = &SiteDefinition{URLs: []string{"https://mirror.example.net/"}}
	assert.True(t, d.isSiteHost("mirror.example.net"), "站点定义里的备用域名也算本站")

	ip := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "http://192.168.1.2:8080"})
	assert.True(t, ip.isSiteHost("192.168.1.2"))
	assert.False(t, ip.isSiteHost("192.168.1.3"))
}

func TestNexusPHPDriver_ParseDownload_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	html := `<html><body><a href="/download.php?id=1&passkey=x">dl</a></body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	_, err := d.ParseDownload(NexusPHPResponse{Document: doc})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP 404")
}

func TestNexusPHPDriver_ParseDownload_Empty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	html := `<html><body><a href="/download.php?id=1&passkey=x">dl</a></body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	_, err := d.ParseDownload(NexusPHPResponse{Document: doc})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty torrent file")
}

func TestNexusPHPDriver_FetchSeedingStatus_ExecuteError(t *testing.T) {
	fastUserInfoRetries(t)
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "http://127.0.0.1:1", Cookie: "c=1"})
	_, _, err := d.FetchSeedingStatus(context.Background(), "42")
	require.Error(t, err)
}

func TestFilterNames(t *testing.T) {
	filters := []Filter{{Name: "parseSize"}, {Name: "regex", Args: []any{"x"}}}
	assert.Equal(t, []string{"parseSize", "regex"}, filterNames(filters))
	assert.Empty(t, filterNames(nil))
}

func TestBuildCurlCommand(t *testing.T) {
	cmd := buildCurlCommand("GET", "https://x.com/a", map[string]string{"Cookie": "c='v'"})
	assert.Contains(t, cmd, "curl -X GET")
	assert.Contains(t, cmd, "'https://x.com/a'")
	assert.Contains(t, cmd, "Cookie:")
}

func TestIsHexString(t *testing.T) {
	assert.True(t, isHexString("abcDEF0123456789"))
	assert.False(t, isHexString("xyz"))
	assert.True(t, isHexString(""))
}

func TestNewNexusPHPDriverWithFailover(t *testing.T) {
	GetGlobalRegistry().RegisterURLs(SiteName("failtest"), []string{"https://a.example", "https://b.example"})
	d := NewNexusPHPDriverWithFailover(SiteName("failtest"), "cookie=1")
	require.NotNil(t, d)
	assert.Equal(t, "https://a.example", d.BaseURL)
	assert.NotNil(t, d.failoverClient)
}

func TestNexusPHPDriver_ExecuteWithFailover(t *testing.T) {
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body><table class="torrents"></table></body></html>`))
	}))
	defer good.Close()

	GetGlobalRegistry().RegisterURLs(SiteName("failtest2"), []string{good.URL})
	d := NewNexusPHPDriverWithFailover(SiteName("failtest2"), "cookie=1")
	require.NotNil(t, d.failoverClient)
	res, err := d.Execute(context.Background(), NexusPHPRequest{Path: "/torrents.php"})
	require.NoError(t, err)
	require.NotNil(t, res.Document)
}

// ---------------------------------------------------------------------------
// mtorrent_driver.go — UnmarshalJSON, ParseDownload, Execute failover,
// GetBonusPerHour/GetPeerStatistics error paths, mapMTorrentRole,
// getMTeamCategoryName, WithFailover
// ---------------------------------------------------------------------------

func TestNexusPHPDriver_GetUserInfoWithDefinition(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "userdetails.php"):
			_, _ = w.Write([]byte(`<html><body><table>
				<tr><td class="rowhead">上传量</td><td>1.50 TB</td></tr>
				<tr><td class="rowhead">下载量</td><td>500.00 GB</td></tr>
			</table></body></html>`))
		default:
			_, _ = w.Write([]byte(`<html><body>
				<a href="userdetails.php?id=123">MyName</a>
			</body></html>`))
		}
	}))
	defer server.Close()

	def := &SiteDefinition{
		ID:     "npdef",
		Name:   "NPDef",
		Schema: SchemaNexusPHP,
		UserInfo: &UserInfoConfig{
			Process: []UserInfoProcess{
				{
					RequestConfig: RequestConfig{URL: "/index.php", ResponseType: "document"},
					Fields:        []string{"id", "name"},
				},
				{
					RequestConfig: RequestConfig{URL: "/userdetails.php", ResponseType: "document"},
					Assertion:     map[string]string{"id": "params.id"},
					Fields:        []string{"uploaded", "downloaded"},
				},
			},
			Selectors: map[string]FieldSelector{
				"id":   {Selector: []string{"a[href*='userdetails.php']"}, Attr: "href", Filters: []Filter{{Name: "querystring", Args: []any{"id"}}}},
				"name": {Selector: []string{"a[href*='userdetails.php']"}},
				"uploaded": {
					Selector: []string{"td.rowhead:contains('上传量') + td"},
					Filters:  []Filter{{Name: "parseSize"}},
				},
				"downloaded": {
					Selector: []string{"td.rowhead:contains('下载量') + td"},
					Filters:  []Filter{{Name: "parseSize"}},
				},
			},
		},
	}

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	d.SetSiteDefinition(def)

	info, err := d.GetUserInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "123", info.UserID)
	assert.Equal(t, "MyName", info.Username)
	assert.Greater(t, info.Uploaded, int64(0))
	assert.Greater(t, info.Downloaded, int64(0))
}

func TestNexusPHPDriver_ExtractFieldValue_AttrAndDefault(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	html := `<html><body><a href="/details.php?id=42" title="mytitle">link</a><span class="lvl"></span></body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))

	// href attribute
	v := d.ExtractFieldValuePublic(doc, FieldSelector{Selector: []string{"a"}, Attr: "href"})
	assert.Equal(t, "/details.php?id=42", v)

	// html attribute
	vh := d.ExtractFieldValuePublic(doc, FieldSelector{Selector: []string{"a"}, Attr: "html"})
	assert.Equal(t, "link", vh)

	// default text when no match
	vd := d.ExtractFieldValuePublic(doc, FieldSelector{Selector: []string{"#missing"}, Text: "fallback"})
	assert.Equal(t, "fallback", vd)

	// text with filter
	vf := d.ExtractFieldValuePublic(doc, FieldSelector{Selector: []string{"a"}, Attr: "href", Filters: []Filter{{Name: "querystring", Args: []any{"id"}}}})
	assert.Equal(t, "42", vf)
}

// ---------------------------------------------------------------------------
// hddolby_driver.go — GetTorrentDetail cache-miss refresh path + DownloadWithHash
// ---------------------------------------------------------------------------

func discountElem(t *testing.T, class, src, alt string) *goquery.Selection {
	t.Helper()
	html := `<html><body><img class="` + class + `" src="` + src + `" alt="` + alt + `"></body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	require.NoError(t, err)
	return doc.Find("img")
}

func TestParseDiscountFromElement_Branches(t *testing.T) {
	assert.Equal(t, Discount2xFree, parseDiscountFromElement(discountElem(t, "pro_free2up", "", ""), nil))
	assert.Equal(t, DiscountFree, parseDiscountFromElement(discountElem(t, "pro_free", "", ""), nil))
	assert.Equal(t, DiscountPercent50, parseDiscountFromElement(discountElem(t, "pro_50pctdown", "", ""), nil))
	assert.Equal(t, DiscountPercent30, parseDiscountFromElement(discountElem(t, "pro_30pctdown", "", ""), nil))
	assert.Equal(t, DiscountPercent70, parseDiscountFromElement(discountElem(t, "pro_70pctdown", "", ""), nil))
	assert.Equal(t, Discount2xUp, parseDiscountFromElement(discountElem(t, "pro_2up", "", ""), nil))
	assert.Equal(t, DiscountNone, parseDiscountFromElement(discountElem(t, "normal", "", ""), nil))
	// 2X 50%：类名同时含「50pct」与「2up」，要先认成 2X 50%，不能当成 50%
	assert.Equal(t, Discount2x50, parseDiscountFromElement(discountElem(t, "pro_50pctdown2up", "", ""), nil))
	assert.Equal(t, Discount2x50, parseDiscountFromElement(discountElem(t, "", "", "2X 50%"), nil))
	assert.Equal(t, Discount2x50, parseDiscountFromElement(discountElem(t, "twouphalfdown", "", ""), nil))
	assert.Equal(t, DiscountPercent50, parseDiscountFromElement(discountElem(t, "", "", "50%"), nil))
	assert.Equal(t, DiscountPercent50, parseDiscountFromElement(discountElem(t, "halfdown", "", ""), nil))
	assert.Equal(t, Discount2xFree, parseDiscountFromElement(discountElem(t, "twoupfree", "", ""), nil))
	assert.Equal(t, Discount2xUp, parseDiscountFromElement(discountElem(t, "twoup", "", ""), nil))

	// custom mapping wins
	custom := map[string]DiscountLevel{"specialtag": Discount2x50}
	assert.Equal(t, Discount2x50, parseDiscountFromElement(discountElem(t, "specialtag", "", ""), custom))

	// match via src/alt
	assert.Equal(t, DiscountFree, parseDiscountFromElement(discountElem(t, "", "free.gif", ""), nil))
	assert.Equal(t, DiscountFree, parseDiscountFromElement(discountElem(t, "", "", "FREE"), nil))
}

// ---------------------------------------------------------------------------
// ParseDetail — subtitle, info hash, custom selector, form-action strategies
// ---------------------------------------------------------------------------

func TestNexusPHPDriver_ParseDetail_SubtitleAndHash(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	html := `<html><body><table>
		<tr><td class="rowhead">下载链接</td><td><a href="download.php?id=9&passkey=k">dl</a></td></tr>
		<tr><td class="rowhead">副标题</td><td>My Subtitle</td></tr>
		<tr><td class="no_border_wide">Hash码: 303a850dedc19e60bd7cc814f60e0e28d7f2c202</td></tr>
	</table></body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	detail, err := d.ParseDetail(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Contains(t, detail.DownloadURL, "download.php")
	assert.Equal(t, "My Subtitle", detail.Subtitle)
	assert.Equal(t, "303a850dedc19e60bd7cc814f60e0e28d7f2c202", detail.InfoHash)
}

func TestNexusPHPDriver_ParseDetail_FormAction_Cov4(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	html := `<html><body>
		<form action="download.php?id=55"></form>
	</body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	detail, err := d.ParseDetail(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Contains(t, detail.DownloadURL, "download.php?id=55")
}

func TestNexusPHPDriver_ParseDetail_NilDoc(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	_, err := d.ParseDetail(NexusPHPResponse{})
	assert.ErrorIs(t, err, ErrParseError)
}

// ---------------------------------------------------------------------------
// base_site.go — Download error paths, GetUserInfo error
// ---------------------------------------------------------------------------

func TestIsLoginPage_Branches(t *testing.T) {
	panel, _ := goquery.NewDocumentFromReader(strings.NewReader(`<div class="login-panel"></div>`))
	assert.True(t, isLoginPage(panel))

	title, _ := goquery.NewDocumentFromReader(strings.NewReader(`<title>登录</title><input name="username"><input name="password">`))
	assert.True(t, isLoginPage(title))

	meta, _ := goquery.NewDocumentFromReader(strings.NewReader(`<meta http-equiv="refresh" content="0;url=login.php">`))
	assert.True(t, isLoginPage(meta))

	normal, _ := goquery.NewDocumentFromReader(strings.NewReader(`<div>hello</div>`))
	assert.False(t, isLoginPage(normal))
}

func TestIs2FAPage_Branches(t *testing.T) {
	script, _ := goquery.NewDocumentFromReader(strings.NewReader(`<script>window.location='take2fa.php'</script>`))
	assert.True(t, is2FAPage(script))

	form, _ := goquery.NewDocumentFromReader(strings.NewReader(`<form action="/take2fa"></form>`))
	assert.True(t, is2FAPage(form))

	title, _ := goquery.NewDocumentFromReader(strings.NewReader(`<title>两步验证</title>`))
	assert.True(t, is2FAPage(title))

	normal, _ := goquery.NewDocumentFromReader(strings.NewReader(`<div>hi</div>`))
	assert.False(t, is2FAPage(normal))
}

// ---------------------------------------------------------------------------
// ParseUserInfo / ParseUserDetails — NexusPHP transfer row parsing
// ---------------------------------------------------------------------------

func TestNexusPHPDriver_ParseUserInfo_InfoBlock(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	html := `<html><body>
		<div id="info_block"><a class="User_Name" href="userdetails.php?id=88">Alice</a></div>
		<table><tr><td class="rowhead">上传量</td><td>2.00 TB</td></tr>
		<tr><td class="rowhead">下载量</td><td>1.00 TB</td></tr>
		<tr><td class="rowhead">分享率</td><td>2.00</td></tr>
		<tr><td class="rowhead">魔力值</td><td>5000</td></tr>
		<tr><td class="rowhead">等级</td><td>Power User</td></tr></table>
	</body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	info, err := d.ParseUserInfo(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Equal(t, "Alice", info.Username)
	assert.Equal(t, "88", info.UserID)
	assert.Greater(t, info.Uploaded, int64(0))
	assert.Greater(t, info.Downloaded, int64(0))
}

func TestNexusPHPDriver_ParseUserDetails_TransferRow_Cov4(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	html := `<html><body><table>
		<tr><td class="rowhead">用户名</td><td class="rowfollow">Bob</td></tr>
		<tr><td class="rowhead">传输</td><td class="rowfollow">上传量: 1.5 TB 下载量: 500 GB 分享率: 3.0</td></tr>
		<tr><td class="rowhead">魔力值</td><td class="rowfollow">123,456 (详情)</td></tr>
		<tr><td class="rowhead">等级</td><td class="rowfollow">Elite User</td></tr>
		<tr><td class="rowhead">上次访问</td><td class="rowfollow">2024-06-01 12:00:00</td></tr>
		<tr><td class="rowhead">上次登录</td><td class="rowfollow">2024-05-30 09:00:00</td></tr>
	</table></body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	info, err := d.ParseUserDetails(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Greater(t, info.Uploaded, int64(0))
	assert.Greater(t, info.Downloaded, int64(0))
	assert.InDelta(t, 3.0, info.Ratio, 0.01)
	assert.Equal(t, "Elite User", info.Rank)
	assert.Greater(t, info.LastAccess, int64(0))
	assert.Greater(t, info.LastLogin, int64(0))
}

// ---------------------------------------------------------------------------
// unit3d_driver.go — ParseSearch full item mapping
// ---------------------------------------------------------------------------

func TestNexusPHPDriver_FetchSeedingStatus_TableRows(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body><table>
			<tr><th>name</th><th>x</th><th>size</th></tr>
			<tr><td>t1</td><td>-</td><td>1.00 GB</td></tr>
			<tr><td>t2</td><td>-</td><td>2.00 GB</td></tr>
		</table></body></html>`))
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	seeding, size, err := d.FetchSeedingStatus(context.Background(), "42")
	require.NoError(t, err)
	assert.Equal(t, 2, seeding)
	assert.Greater(t, size, int64(0))
}

func TestNexusPHPDriver_ParseSeedingStatus_PipeFormat(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	html := `<html><body><div><div>10 | 100 GB</div></div></body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	seeding, size, err := d.ParseSeedingStatus(NexusPHPResponse{Document: doc, RawBody: []byte(html)})
	require.NoError(t, err)
	assert.Equal(t, 10, seeding)
	assert.Greater(t, size, int64(0))
}

// upstreamSeedingPage 按上游 NexusPHP（xiaomlove/nexusphp）public/getusertorrentlistajax.php 的输出拼出
// type=seeding 那一页：先是「<b>条数</b>条记录 | 总大小：体积」的汇总，再是分页条和当前页（每页 100 条）的表格。
// 汇总里的条数和体积是全部做种的合计，表格只有当前页。
func upstreamSeedingPage(summary string) string {
	row := `<tr><td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="torrents.php?allsec=1&amp;cat=401"><img src="pic/cattrans.gif" alt="Movies" /></a></td>
<td class="rowfollow" width="100%" align="left"><a href="details.php?id=101&amp;hit=1" title="Demo.2025.1080p"><b>Demo.2025.1080p</b></a><br />演示</td>
<td class="rowfollow nowrap" align="center">2025-01-01<br/>12:00:00</td><td class="rowfollow" align="center">1.23<br />GB</td>
<td class="rowfollow" align="center">10</td><td class="rowfollow" align="center">0</td><td class="rowfollow" align="center">2.00<br />GB</td>
<td class="rowfollow" align="center">1.23<br />GB</td><td class="rowfollow" align="center">1.626</td><td class="rowfollow" align="center">3天</td>
<td class="rowfollow" align="center">qBittorrent 5.0<br/>51413</td><td class="rowfollow" align="center"><span class="nowrap">192.0.2.1</span></td><td class="rowfollow" align="center"></td></tr>
`
	return `<br/><div style="display: flex;justify-content: space-between"><div>` + summary + `</div><div></div></div>` +
		`<p align="center" class='nexus-pagination'><b>1</b> <a href="getusertorrentlistajax.php?page=1">2</a></p>` +
		`<table border="1" cellspacing="0" cellpadding="5" width="100%"><tr><td class="colhead" style="padding: 0px">类型</td><td class="colhead" align="center">标题</td>` +
		`<td class="colhead" align="center">发布时间</td><td class="colhead" align="center"><img class="size" src="pic/trans.gif" alt="size" title="大小" /></td></tr>` +
		row + row + "</table>\n"
}

func TestNexusPHPDriver_ParseSeedingStatus_UpstreamSummary(t *testing.T) {
	// 上游三种语言包的 text_record / text_total_size（lang/{chs,cht,en}/lang_getusertorrentlistajax.php）。
	tb := 2.756
	want := int64(tb * 1024 * 1024 * 1024 * 1024)
	cases := map[string]string{
		"chs": `<b>101</b> 条记录 | 总大小：2.756 TB`,
		"cht": `<b>101</b>條記錄 | 總大小：2.756 TB`,
		"en":  `<b>101</b> records | Total size: 2.756 TB`,
	}
	for name, summary := range cases {
		t.Run(name, func(t *testing.T) {
			html := upstreamSeedingPage(summary)
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
			require.NoError(t, err)
			d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
			seeding, size, err := d.ParseSeedingStatus(NexusPHPResponse{Document: doc, RawBody: []byte(html)})
			require.NoError(t, err)
			// 用汇总的合计，不是当前页两行的累加
			assert.Equal(t, 101, seeding)
			assert.Equal(t, want, size)
		})
	}
}

// TJUPT 的做种列表开头是「<b>58</b>条记录 - 总大小3.127 TiB<br />」（2026-11-01 在站点上看的格式，数字是示例），后面是全部做种的表格。
// 第一行标题里的「[2.21GiB]」会让表格累加把标题列当成体积列，所以要用汇总。
func TestNexusPHPDriver_ParseSeedingStatus_TotalSizeSummary(t *testing.T) {
	html := `<b>58</b>条记录 - 总大小3.127 TiB<br /><table class='coltable table-left torrentlist'><tr>` +
		`<td class="colhead">类型</td><td class="colhead">标题</td><td class="colhead"><img class="size" src="pic/trans.gif" alt="size" title="大小" /></td></tr>` +
		`<tr><td class="rowfollow">软件</td><td class="rowfollow"><a href="details.php?id=1&amp;hit=1"><b>[Windows][Demo][2.21GiB][安装包]</b></a></td><td class="rowfollow">3.00<br />GiB</td></tr>` +
		`</table>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	require.NoError(t, err)
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	seeding, size, err := d.ParseSeedingStatus(NexusPHPResponse{Document: doc, RawBody: []byte(html)})
	require.NoError(t, err)
	assert.Equal(t, 58, seeding)
	tib := 3.127
	assert.Equal(t, int64(tib*1024*1024*1024*1024), size)
}

// hdskySeedingPage 按 HDSky 的做种列表拼（2026-11-02 在站点上看的结构，标题是示例）：开头只有「<b>N</b>条记录」、没有总体积，
// 表头 类型|标题|大小|种子数|下载数|上传|下载|分享率，体积格是「90.55<br />GB」。
func hdskySeedingPage(titles, sizes []string) string {
	var b strings.Builder
	b.WriteString(`<b>` + strconv.Itoa(len(titles)) + `</b>条记录<br /><table border="1" cellspacing="0" cellpadding="5"><tr>` +
		`<td class="colhead">类型</td><td class="colhead">标题</td><td class="colhead">大小</td><td class="colhead">种子数</td>` +
		`<td class="colhead">下载数</td><td class="colhead">上传</td><td class="colhead">下载</td><td class="colhead">分享率</td></tr>`)
	for i, title := range titles {
		num, unit, _ := strings.Cut(sizes[i], " ")
		b.WriteString(`<tr><td class="rowfollow"><img src="pic/cattrans.gif" alt="Movies" /></td>` +
			`<td class="rowfollow"><a href="details.php?id=` + strconv.Itoa(100+i) + `&amp;hit=1" title="` + title + `"><b>` + title + `</b></a><br />副标题</td>` +
			`<td class="rowfollow">` + num + `<br />` + unit + `</td><td class="rowfollow">91</td><td class="rowfollow">5</td>` +
			`<td class="rowfollow">15.32<br />GB</td><td class="rowfollow">0.00<br />KB</td><td class="rowfollow">Inf.</td></tr>`)
	}
	b.WriteString(`</table>`)
	return b.String()
}

// 第一行标题里有「1940 Blu-ray」「10bit」这类字样时，按第一行猜体积列会猜成标题列；标题「The Movie 2160p UHD」又会被当成 2160 PiB，
// 合计出几千 PB。体积列要按表头「大小」找，只加真是体积的格子。
func TestNexusPHPDriver_ParseSeedingStatus_SizeColumnFromHeader(t *testing.T) {
	titles := []string{
		"Casablanca 1940 Blu-ray 1080p AVC REMUX",
		"Some.Show.2023.2160p.WEB-DL.H265.10bit.DDP5.1-HDSWEB",
		"Another.Movie.2024.2160p.UHD.BluRay.x265-HDS",
		"The Movie 2160p UHD Blu-ray HEVC DTS-HD MA 5.1-HDSky",
	}
	sizes := []string{"90.55 GB", "12.50 GB", "1.25 TB", "60.00 GB"}
	html := hdskySeedingPage(titles, sizes)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	require.NoError(t, err)
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	seeding, size, err := d.ParseSeedingStatus(NexusPHPResponse{Document: doc, RawBody: []byte(html)})
	require.NoError(t, err)
	assert.Equal(t, 4, seeding)
	gib := float64(1 << 30)
	want := int64(90.55*gib) + int64(12.50*gib) + int64(1.25*1024*gib) + int64(60*gib)
	assert.Equal(t, want, size, "体积列是表头写着「大小」的第 3 列，不是标题列")
}

// 表头认不出时，按第一行里整格就是一个体积（数字加单位）的格子定列；标题里夹着的「10bit」「2160p」不算。
func TestNexusPHPDriver_ParseSeedingStatus_SizeColumnWholeCellFallback(t *testing.T) {
	html := `<table><tr><td>a</td><td>b</td><td>c</td></tr>` +
		`<tr><td>Movie</td><td>Show.S01.2160p.WEB-DL.H265.10bit-XX</td><td>2.00<br />GiB</td></tr>` +
		`<tr><td>Movie</td><td>Film.2020.2160p.UHD.BluRay-XX</td><td>3.00<br />GiB</td></tr></table>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	require.NoError(t, err)
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	seeding, size, err := d.ParseSeedingStatus(NexusPHPResponse{Document: doc, RawBody: []byte(html)})
	require.NoError(t, err)
	assert.Equal(t, 2, seeding)
	assert.Equal(t, int64(5)<<30, size)
}

// 找不到体积列（表头没有、第一行也没有整格的体积），或者体积列一格也读不出来时不猜：做种数照样报，
// 体积报 ErrSeedingSizeUnknown（按没取到算，保存时沿用上一次的），不当成 0。
func TestNexusPHPDriver_ParseSeedingStatus_SizeUnknown(t *testing.T) {
	cases := map[string]string{
		"no size column": `<table><tr><td>a</td><td>b</td><td>c</td></tr>` +
			`<tr><td>Movie</td><td>Show.S01.2160p.10bit-XX</td><td>-</td></tr></table>`,
		"size column without a size": `<table><tr><td>类型</td><td>标题</td><td>大小</td></tr>` +
			`<tr><td>Movie</td><td>Show.S01.2160p.10bit-XX</td><td>-</td></tr></table>`,
		"malformed size": `<table><tr><td>类型</td><td>标题</td><td>大小</td></tr>` +
			`<tr><td>Movie</td><td>Show.S01.2160p.10bit-XX</td><td>1.2.3<br />GB</td></tr></table>`,
	}
	for name, html := range cases {
		t.Run(name, func(t *testing.T) {
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
			require.NoError(t, err)
			d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
			seeding, size, err := d.ParseSeedingStatus(NexusPHPResponse{Document: doc, RawBody: []byte(html)})
			require.ErrorIs(t, err, ErrSeedingSizeUnknown)
			assert.Equal(t, 1, seeding)
			assert.Zero(t, size)
		})
	}
}

// 上游 NexusPHP 的表头是图标（<img class="size" alt="size" title="大小" />），没有文字：按图标的 title、alt、class 认。
func TestNexusPHPDriver_ParseSeedingStatus_SizeColumnFromHeaderImage(t *testing.T) {
	html := `<table border="1" cellspacing="0" cellpadding="5"><tr><td class="colhead">类型</td>` +
		`<td class="colhead" align="center">标题</td><td class="colhead" align="center"><img class="size" src="pic/trans.gif" alt="size" title="大小" /></td>` +
		`<td class="colhead" align="center"><img class="seeders" src="pic/trans.gif" alt="seeders" title="种子数" /></td></tr>` +
		`<tr><td class="rowfollow">Movie</td><td class="rowfollow">Casablanca 1940 Blu-ray 1080p</td><td class="rowfollow">1.50<br />GB</td><td class="rowfollow">12</td></tr>` +
		`<tr><td class="rowfollow">TV</td><td class="rowfollow">The Show 2160p UHD</td><td class="rowfollow">512.00<br />MB</td><td class="rowfollow">3</td></tr></table>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	require.NoError(t, err)
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	seeding, size, err := d.ParseSeedingStatus(NexusPHPResponse{Document: doc, RawBody: []byte(html)})
	require.NoError(t, err)
	assert.Equal(t, 2, seeding)
	assert.Equal(t, int64(1.5*float64(1<<30))+int64(512)<<20, size)
}

func TestNexusPHPDriver_ParseSeedingStatus_NilDoc(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	_, _, err := d.ParseSeedingStatus(NexusPHPResponse{})
	assert.ErrorIs(t, err, ErrParseError)
}

// ---------------------------------------------------------------------------
// GuessUserLevelID — VIP & manager group branches
// ---------------------------------------------------------------------------

func TestNexusPHPDriver_GetUserInfoWithDefinition_SessionExpired(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body><form action="takelogin.php"></form></body></html>`))
	}))
	defer server.Close()

	def := &SiteDefinition{
		ID:     "npdef2",
		Schema: SchemaNexusPHP,
		UserInfo: &UserInfoConfig{
			Process: []UserInfoProcess{
				{RequestConfig: RequestConfig{URL: "/index.php"}, Fields: []string{"id"}},
			},
			Selectors: map[string]FieldSelector{"id": {Selector: []string{"#id"}}},
		},
	}
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	d.SetSiteDefinition(def)
	_, err := d.GetUserInfo(context.Background())
	require.Error(t, err)
}

// ---------------------------------------------------------------------------
// NewDBUserInfoRepo — success path
// ---------------------------------------------------------------------------

func newLegacyUserInfoServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "userdetails.php") {
			_, _ = w.Write([]byte(`<html><body><table>
				<tr><td class="rowhead">用户名</td><td class="rowfollow">LegacyUser</td></tr>
				<tr><td class="rowhead">上传量</td><td class="rowfollow">1.50 TB</td></tr>
				<tr><td class="rowhead">下载量</td><td class="rowfollow">500.00 GB</td></tr>
			</table></body></html>`))
			return
		}
		_, _ = w.Write([]byte(`<html><body>
			<div id="info_block"><a class="User_Name" href="userdetails.php?id=555">LegacyUser</a></div>
		</body></html>`))
	}))
}

func TestNexusPHPDriver_GetUserInfoLegacy(t *testing.T) {
	server := newLegacyUserInfoServer(t)
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	// no site definition -> legacy path
	info, err := d.GetUserInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "LegacyUser", info.Username)
	assert.Greater(t, info.Uploaded, int64(0))
}

// ---------------------------------------------------------------------------
// ParseDetail — DetailDownloadLink custom selector (form + link)
// ---------------------------------------------------------------------------

func TestNexusPHPDriver_ParseDetail_CustomSelector(t *testing.T) {
	sel := DefaultNexusPHPSelectors()
	sel.DetailDownloadLink = "a.customdl"
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com", Selectors: &sel})
	html := `<html><body><a class="customdl" href="/dl?id=1">go</a></body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	detail, err := d.ParseDetail(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Equal(t, "/dl?id=1", detail.DownloadURL)
}

func TestNexusPHPDriver_ParseDetail_Strategy4IDOnly(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	html := `<html><body><a href="download.php?id=42">go</a></body></html>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	detail, err := d.ParseDetail(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Contains(t, detail.DownloadURL, "id=42")
}

// ---------------------------------------------------------------------------
// registry.CreateSite — success creating each supported kind
// ---------------------------------------------------------------------------

func TestNexusPHPDriver_ExtractFieldValuePublic(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	doc := mustDoc(t, `<div id="v">hello</div>`)
	sel := FieldSelector{Selector: []string{"#v"}}
	assert.Equal(t, "hello", d.ExtractFieldValuePublic(doc, sel))
}

func mustDoc(t *testing.T, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	require.NoError(t, err)
	return doc
}

func TestTruncateStr(t *testing.T) {
	assert.Equal(t, "abc", truncateStr("abc", 10))
	assert.Equal(t, "ab...", truncateStr("abcdef", 2))
}

func TestNexusPHPDriver_GetSiteDefinition(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	assert.Nil(t, d.GetSiteDefinition())
	def := &SiteDefinition{ID: "x"}
	d.SetSiteDefinition(def)
	assert.Equal(t, def, d.GetSiteDefinition())
}

func TestNexusPHPDriver_getSiteID(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://hdsky.me"})
	assert.Equal(t, "hdsky", d.getSiteID())
	d.SetSiteDefinition(&SiteDefinition{ID: "custom"})
	assert.Equal(t, "custom", d.getSiteID())
}

func TestExtractUserID(t *testing.T) {
	assert.Equal(t, "12345", extractUserID("userdetails.php?id=12345"))
	assert.Equal(t, "", extractUserID("no id here"))
}

func TestExtractTorrentIDFromURL(t *testing.T) {
	assert.Equal(t, "42", extractTorrentIDFromURL("https://x.com/details.php?id=42"))
	assert.Equal(t, "99", extractTorrentIDFromURL("https://x.com/torrents/99/name"))
	assert.Equal(t, "", extractTorrentIDFromURL("https://x.com/nothing"))
	assert.Equal(t, "", extractTorrentIDFromURL("://bad"))
}

func TestExtractSiteIDFromURL(t *testing.T) {
	assert.Equal(t, "hdsky", extractSiteIDFromURL("https://hdsky.me"))
	assert.Equal(t, "mteam", extractSiteIDFromURL("https://api.m-team.cc"))
	assert.Equal(t, "", extractSiteIDFromURL("://bad"))
	assert.Equal(t, "localhost", extractSiteIDFromURL("http://localhost:8080"))
}

func TestExtractNumber(t *testing.T) {
	assert.Equal(t, "123456", extractNumber("123,456 (详情)"))
	assert.Equal(t, "3.14", extractNumber("pi is 3.14"))
	assert.Equal(t, "", extractNumber("no digits"))
}

func TestExtractValueFromTransfer(t *testing.T) {
	text := "上传量: 1.5 TB 下载量: 500 GB 分享率: 3.5"
	assert.Equal(t, "3.5", extractValueFromTransfer(text, "分享率", "Ratio"))
	assert.Equal(t, "", extractValueFromTransfer(text, "NotThere"))
}

func TestExtractSizeFromTransfer(t *testing.T) {
	text := "上传量: 1.5 TB 下载量: 500 GB"
	up := extractSizeFromTransfer(text, "上传量", "Uploaded")
	assert.Greater(t, up, int64(0))
	assert.Equal(t, int64(0), extractSizeFromTransfer(text, "NotThere"))
}

func TestFindTextByLabel(t *testing.T) {
	doc := mustDoc(t, `<table><tr><td>上传量</td><td>1.5 TB</td></tr></table>`)
	assert.Equal(t, "1.5 TB", findTextByLabel(doc, "上传量"))
	assert.Equal(t, "", findTextByLabel(doc, "不存在"))
}

func TestFindInfoBlockValue(t *testing.T) {
	doc := mustDoc(t, `<div id="info_block">魔力值: 12345 | 上传量: 1.5 TB</div>`)
	assert.Equal(t, "12345", findInfoBlockValue(doc, "魔力值"))
	assert.Equal(t, "", findInfoBlockValue(doc, "不存在"))

	empty := mustDoc(t, `<div>nothing</div>`)
	assert.Equal(t, "", findInfoBlockValue(empty, "魔力值"))
}

func TestNexusPHPDriver_PrepareUserDetails(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	req, err := d.PrepareUserDetails("777")
	require.NoError(t, err)
	assert.Equal(t, "/userdetails.php", req.Path)
	assert.Equal(t, "777", req.Params.Get("id"))
}

func TestNexusPHPDriver_ParseUserInfo(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})

	// nil doc -> parse error
	_, err := d.ParseUserInfo(NexusPHPResponse{})
	assert.ErrorIs(t, err, ErrParseError)

	html := `<html><body>
	<div id="info_block">
		<a class="User_Name" href="userdetails.php?id=888">tester</a>
		上传量: 1.5 TB 下载量: 500 GB 分享率: 3.0 魔力值: 12345 等级: Power User
	</div>
	</body></html>`
	doc := mustDoc(t, html)
	info, err := d.ParseUserInfo(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Equal(t, "tester", info.Username)
	assert.Equal(t, "888", info.UserID)
	assert.Greater(t, info.Uploaded, int64(0))
}

func TestNexusPHPDriver_ParseUserDetails(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})

	_, err := d.ParseUserDetails(NexusPHPResponse{})
	assert.ErrorIs(t, err, ErrParseError)

	html := `<html><body>
	<table>
		<tr><td class="rowhead">用户名</td><td class="rowfollow">tester</td></tr>
		<tr><td class="rowhead">上传量</td><td class="rowfollow">1.5 TB</td></tr>
		<tr><td class="rowhead">下载量</td><td class="rowfollow">500 GB</td></tr>
		<tr><td class="rowhead">分享率</td><td class="rowfollow">3.0</td></tr>
		<tr><td class="rowhead">魔力值</td><td class="rowfollow">12,345 (详情)</td></tr>
		<tr><td class="rowhead">等级</td><td class="rowfollow">Power User</td></tr>
		<tr><td class="rowhead">上次访问</td><td class="rowfollow">2024-06-01 12:00:00</td></tr>
		<tr><td class="rowhead">上次登录</td><td class="rowfollow">2024-06-02 09:00:00</td></tr>
	</table>
	</body></html>`
	doc := mustDoc(t, html)
	info, err := d.ParseUserDetails(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Equal(t, "tester", info.Username)
	assert.Greater(t, info.Uploaded, int64(0))
	assert.Greater(t, info.Downloaded, int64(0))
	assert.InDelta(t, 3.0, info.Ratio, 0.01)
	assert.InDelta(t, 12345, info.Bonus, 0.5)
	assert.Equal(t, "Power User", info.Rank)
	assert.Greater(t, info.LastAccess, int64(0))
	assert.Greater(t, info.LastLogin, int64(0))
}

func TestNexusPHPDriver_ParseUserDetails_TransferRow(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	html := `<html><body>
	<table>
		<tr><td class="rowhead">传输</td><td class="rowfollow">上传量: 2.0 TB 下载量: 1.0 TB 分享率: 2.0</td></tr>
		<tr><td class="rowhead">做种积分</td><td class="rowfollow">42</td></tr>
	</table>
	</body></html>`
	doc := mustDoc(t, html)
	info, err := d.ParseUserDetails(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Greater(t, info.Uploaded, int64(0))
	assert.Greater(t, info.Downloaded, int64(0))
	assert.InDelta(t, 2.0, info.Ratio, 0.01)
	assert.Equal(t, 42, info.Seeding)
}

func TestNexusPHPDriver_getUserInfoLegacy(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if strings.Contains(r.URL.Path, "userdetails") {
			w.Write([]byte(`<html><body><table>
				<tr><td class="rowhead">用户名</td><td class="rowfollow">detailname</td></tr>
				<tr><td class="rowhead">上传量</td><td class="rowfollow">2.0 TB</td></tr>
				<tr><td class="rowhead">下载量</td><td class="rowfollow">1.0 TB</td></tr>
				<tr><td class="rowhead">分享率</td><td class="rowfollow">2.0</td></tr>
			</table></body></html>`))
			return
		}
		w.Write([]byte(`<html><body>
			<div id="info_block"><a class="User_Name" href="userdetails.php?id=888">tester</a></div>
		</body></html>`))
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	info, err := d.GetUserInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "detailname", info.Username)
	assert.Greater(t, info.Uploaded, int64(0))
}

func TestNexusPHPDriver_getUserInfoWithDefinition(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		switch {
		case strings.Contains(r.URL.Path, "userdetails"):
			w.Write([]byte(`<html><body><table>
				<tr><td class="rowhead">上传量</td><td class="rowfollow" id="up">91970600</td></tr>
			</table></body></html>`))
		case strings.Contains(r.URL.Path, "getusertorrentlistajax"):
			w.Write([]byte(`<html><body><b>10</b>条记录，共计<b>2.5 TB</b><table></table></body></html>`))
		default:
			w.Write([]byte(`<html><body><a id="uid" href="userdetails.php?id=888">tester</a></body></html>`))
		}
	}))
	defer server.Close()

	def := &SiteDefinition{
		ID: "testsite",
		UserInfo: &UserInfoConfig{
			Process: []UserInfoProcess{
				{
					RequestConfig: RequestConfig{URL: "/index.php", ResponseType: "document"},
					Fields:        []string{"id", "name"},
				},
				{
					RequestConfig: RequestConfig{URL: "/userdetails.php", ResponseType: "document"},
					Assertion:     map[string]string{"id": "params.id"},
					Fields:        []string{"uploaded"},
				},
			},
			Selectors: map[string]FieldSelector{
				"id":       {Selector: []string{"#uid"}, Attr: "href", Filters: []Filter{{Name: "querystring", Args: []any{"id"}}}},
				"name":     {Selector: []string{"#uid"}},
				"uploaded": {Selector: []string{"#up"}},
			},
		},
	}

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	d.SetSiteDefinition(def)

	info, err := d.GetUserInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "888", info.UserID)
	assert.Equal(t, "tester", info.Username)
	assert.Equal(t, int64(91970600), info.Uploaded)
	// seeding status fetched via fallback since no seedingSize selector
	assert.Greater(t, info.SeederSize, int64(0))
}

func TestNexusPHPDriver_setUserInfoField(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	info := &UserInfo{}

	d.setUserInfoField(info, "id", "5")
	assert.Equal(t, "5", info.UserID)
	d.setUserInfoField(info, "name", "bob")
	assert.Equal(t, "bob", info.Username)
	d.setUserInfoField(info, "uploaded", "1.5 GB")
	assert.Greater(t, info.Uploaded, int64(0))
	d.setUserInfoField(info, "downloaded", "500 MB")
	assert.Greater(t, info.Downloaded, int64(0))
	d.setUserInfoField(info, "ratio", "3.0")
	assert.InDelta(t, 3.0, info.Ratio, 0.01)
	d.setUserInfoField(info, "bonus", "12345")
	assert.InDelta(t, 12345, info.Bonus, 0.5)
	d.setUserInfoField(info, "levelName", "PU")
	assert.Equal(t, "PU", info.LevelName)
	d.setUserInfoField(info, "seedingBonus", "100")
	assert.InDelta(t, 100, info.SeedingBonus, 0.5)
	d.setUserInfoField(info, "bonusPerHour", "5.5")
	assert.InDelta(t, 5.5, info.BonusPerHour, 0.01)
	d.setUserInfoField(info, "joinTime", "1600000000")
	assert.Equal(t, int64(1600000000), info.JoinDate)
	d.setUserInfoField(info, "lastAccessAt", "1700000000")
	assert.Equal(t, int64(1700000000), info.LastAccess)
	d.setUserInfoField(info, "lastLoginAt", "1710000000")
	assert.Equal(t, int64(1710000000), info.LastLogin)
	d.setUserInfoField(info, "messageCount", "3")
	assert.Equal(t, 3, info.UnreadMessageCount)
	d.setUserInfoField(info, "hnrUnsatisfied", "2")
	assert.Equal(t, 2, info.HnRUnsatisfied)
	d.setUserInfoField(info, "hnrPreWarning", "1")
	assert.Equal(t, 1, info.HnRPreWarning)
	d.setUserInfoField(info, "seeding", "10")
	assert.Equal(t, 10, info.Seeding)
	d.setUserInfoField(info, "leeching", "1")
	assert.Equal(t, 1, info.Leeching)
	d.setUserInfoField(info, "uploads", "7")
	assert.Equal(t, 7, info.Uploads)
	d.setUserInfoField(info, "trueUploaded", "1 GB")
	assert.Greater(t, info.TrueUploaded, int64(0))
	d.setUserInfoField(info, "trueDownloaded", "1 GB")
	assert.Greater(t, info.TrueDownloaded, int64(0))
	d.setUserInfoField(info, "seederSize", "1 GB")
	assert.Greater(t, info.SeederSize, int64(0))
	d.setUserInfoField(info, "leecherSize", "1 GB")
	assert.Greater(t, info.LeecherSize, int64(0))
}

func TestNexusPHPDriver_FetchSeedingStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<html><body><b>94</b>条记录，共计<b>2.756 TB</b><table></table></body></html>`))
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	seeding, size, err := d.FetchSeedingStatus(context.Background(), "888")
	require.NoError(t, err)
	assert.Equal(t, 94, seeding)
	assert.Greater(t, size, int64(0))
}

func TestNexusPHPDriver_FetchSeedingStatus_NoTable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<html><body>no table here</body></html>`))
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	seeding, size, err := d.FetchSeedingStatus(context.Background(), "888")
	require.NoError(t, err)
	assert.Equal(t, 0, seeding)
	assert.Equal(t, int64(0), size)
}

func TestNexusPHPDriver_GetTorrentDetail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<html><body>
			<input name="torrent_name" value="My.Movie.2024">
			<input name="detail_torrent_id" value="42">
			<h1><font class="free">免费</font><span title="2026-01-20 15:30:00">2天</span></h1>
			<td class="rowhead">基本信息</td><td>大小：16.87 GB</td>
		</body></html>`))
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	item, err := d.GetTorrentDetail(context.Background(), "42", "", "")
	require.NoError(t, err)
	assert.Equal(t, "42", item.ID)
	assert.Equal(t, "My.Movie.2024", item.Title)
}

func TestNexusPHPDriver_GetTorrentDetail_IDFromLink(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "99", r.URL.Query().Get("id"))
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<html><body><input name="torrent_name" value="X"></body></html>`))
	}))
	defer server.Close()

	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
	_, err := d.GetTorrentDetail(context.Background(), "", server.URL+"/details.php?id=99", "")
	require.NoError(t, err)
}

func TestNexusPHPDriver_GetTorrentDetail_NoID(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})
	_, err := d.GetTorrentDetail(context.Background(), "", "", "")
	assert.Error(t, err)
}

func TestNexusPHPDriver_ParseDownload(t *testing.T) {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://x.com"})

	// raw body path (no document)
	data, err := d.ParseDownload(NexusPHPResponse{RawBody: []byte("torrentbytes")})
	require.NoError(t, err)
	assert.Equal(t, []byte("torrentbytes"), data)

	// nil doc + empty body -> error
	_, err = d.ParseDownload(NexusPHPResponse{})
	assert.ErrorIs(t, err, ErrParseError)
}

// 定义里没写 lastAccessAt 的站点：在用户详情页上按通用写法找「最近动向」（保号探测靠它，取不到就报解析失败）。
// 定义自己写了就用它的，不叠加通用写法。
func TestNexusPHPDriver_DefaultLastAccess(t *testing.T) {
	page := func(label string) string {
		return `<html><body><table>
			<tr><td class="rowhead">上传量</td><td>1.50 TB</td></tr>
			<tr><td class="rowhead">` + label + `</td><td class="rowfollow">2026-10-12 08:30:00 (1分钟前)</td></tr>
		</table></body></html>`
	}
	label := "最近动向"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "userdetails.php") {
			_, _ = w.Write([]byte(page(label)))
			return
		}
		_, _ = w.Write([]byte(`<html><body><a href="userdetails.php?id=123">MyName</a></body></html>`))
	}))
	defer server.Close()

	newDef := func(selectors map[string]FieldSelector, fields []string) *SiteDefinition {
		base := map[string]FieldSelector{
			"id":   {Selector: []string{"a[href*='userdetails.php']"}, Attr: "href", Filters: []Filter{{Name: "querystring", Args: []any{"id"}}}},
			"name": {Selector: []string{"a[href*='userdetails.php']"}},
		}
		for k, v := range selectors {
			base[k] = v
		}
		return &SiteDefinition{
			ID: "npdef", Name: "NPDef", Schema: SchemaNexusPHP, TimezoneOffset: "+0800",
			UserInfo: &UserInfoConfig{
				Process: []UserInfoProcess{
					{RequestConfig: RequestConfig{URL: "/index.php", ResponseType: "document"}, Fields: []string{"id", "name"}},
					{RequestConfig: RequestConfig{URL: "/userdetails.php", ResponseType: "document"}, Assertion: map[string]string{"id": "params.id"}, Fields: fields},
				},
				Selectors: base,
			},
		}
	}
	get := func(def *SiteDefinition) UserInfo {
		t.Helper()
		d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
		d.SetSiteDefinition(def)
		info, err := d.GetUserInfo(context.Background())
		require.NoError(t, err)
		return info
	}
	want := time.Date(2026, 10, 12, 8, 30, 0, 0, time.FixedZone("CST", 8*3600)).Unix()

	for _, l := range []string{"最近动向", "上次访问", "最後活動", "Last access"} {
		label = l
		info := get(newDef(nil, []string{"uploaded"}))
		assert.Equal(t, want, info.LastAccess, l)
	}

	// 定义自己写了 lastAccessAt：只按它取（这里故意写一个取不到的选择器）
	label = "最近动向"
	own := newDef(map[string]FieldSelector{"lastAccessAt": {Selector: []string{"#nope"}, Filters: []Filter{{Name: "parseTime"}}}}, []string{"lastAccessAt"})
	assert.Zero(t, get(own).LastAccess)

	// 页面上没有这一行：还是 0
	label = "加入日期"
	assert.Zero(t, get(newDef(nil, []string{"uploaded"})).LastAccess)
}

// #332：定义里没写实际上传 / 下载的站点，在用户详情页「传输」一行按通用写法取；写了的照旧只按自己的。
func TestNexusPHPDriver_DefaultTrueTransfer(t *testing.T) {
	transfer := `<strong>上传量</strong>: 1.50 TB <strong>下载量</strong>: 500.00 GB <strong>实际上传量</strong>: 1.20 TB <strong>实际下载量</strong>: 300.00 GB`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "userdetails.php") {
			_, _ = w.Write([]byte(`<html><body><table>
				<tr><td class="rowhead">传输</td><td class="rowfollow">` + transfer + `</td></tr>
			</table></body></html>`))
			return
		}
		_, _ = w.Write([]byte(`<html><body><a href="userdetails.php?id=123">MyName</a></body></html>`))
	}))
	defer server.Close()

	newDef := func(selectors map[string]FieldSelector) *SiteDefinition {
		base := map[string]FieldSelector{
			"id":   {Selector: []string{"a[href*='userdetails.php']"}, Attr: "href", Filters: []Filter{{Name: "querystring", Args: []any{"id"}}}},
			"name": {Selector: []string{"a[href*='userdetails.php']"}},
		}
		fields := []string{}
		for k, v := range selectors {
			base[k] = v
			fields = append(fields, k)
		}
		return &SiteDefinition{
			ID: "npdef", Name: "NPDef", Schema: SchemaNexusPHP,
			UserInfo: &UserInfoConfig{
				Process: []UserInfoProcess{
					{RequestConfig: RequestConfig{URL: "/index.php", ResponseType: "document"}, Fields: []string{"id", "name"}},
					{RequestConfig: RequestConfig{URL: "/userdetails.php", ResponseType: "document"}, Assertion: map[string]string{"id": "params.id"}, Fields: fields},
				},
				Selectors: base,
			},
		}
	}
	get := func(def *SiteDefinition) UserInfo {
		t.Helper()
		d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
		d.SetSiteDefinition(def)
		info, err := d.GetUserInfo(context.Background())
		require.NoError(t, err)
		return info
	}

	info := get(newDef(nil))
	assert.Equal(t, parseSize("1.20 TB"), info.TrueUploaded)
	assert.Equal(t, parseSize("300.00 GB"), info.TrueDownloaded)

	// 繁体、「真实」的写法也认
	transfer = `<b>真實上傳量</b>：900.00 GB <b>真實下載量</b>：&nbsp;100.00 GB`
	info = get(newDef(nil))
	assert.Equal(t, parseSize("900.00 GB"), info.TrueUploaded)
	assert.Equal(t, parseSize("100.00 GB"), info.TrueDownloaded)

	// 定义自己写了 trueUploaded（这里故意写取不到的）：不用通用写法；trueDownloaded 没写的照样取
	own := newDef(map[string]FieldSelector{"trueUploaded": {Selector: []string{"#nope"}, Filters: []Filter{{Name: "parseSize"}}}})
	info = get(own)
	assert.Zero(t, info.TrueUploaded)
	assert.Equal(t, parseSize("100.00 GB"), info.TrueDownloaded)

	// 没有这两项的页面：都是 0
	transfer = `<strong>上传量</strong>: 1.50 TB <strong>下载量</strong>: 500.00 GB`
	info = get(newDef(nil))
	assert.Zero(t, info.TrueUploaded)
	assert.Zero(t, info.TrueDownloaded)
}

// 定义按分开的「上传量」「下载量」「分享率」几行写、站点用的是标准的「传输」一行时（#752 NovaHD：页面上都是 0 B、0.00），
// 这一页要取的三项按「传输」一行的通用写法再找；「实际上传量」不当成「上传量」；定义取到了的不动。
func TestNexusPHPDriver_GetUserInfo_TransferRowFallback(t *testing.T) {
	transfer := `<table border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded"><strong>分享率</strong>:  <font color="#0d6d00">10.004</font></td></tr>` +
		`<tr><td class="embedded"><strong>实际上传量</strong>:  99.000 TB</td><td class="embedded">&nbsp;&nbsp;<strong>实际下载量</strong>:  88.000 GB</td></tr>` +
		`<tr><td class="embedded"><strong>上传量</strong>:  12.345 TB</td><td class="embedded">&nbsp;&nbsp;<strong>下载量</strong>:  1.234 TB</td></tr></table>`
	extra := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "userdetails.php") {
			_, _ = w.Write([]byte(`<html><body><table>
				<tr><td class="rowhead nowrap" valign="top" align="right">传输</td><td class="rowfollow" valign="top" align="left">` + transfer + `</td></tr>` + extra + `
			</table></body></html>`))
			return
		}
		_, _ = w.Write([]byte(`<html><body><a href="userdetails.php?id=123">MyName</a></body></html>`))
	}))
	defer server.Close()

	def := &SiteDefinition{
		ID: "npxfer", Name: "NPXfer", Schema: SchemaNexusPHP,
		UserInfo: &UserInfoConfig{
			Process: []UserInfoProcess{
				{RequestConfig: RequestConfig{URL: "/index.php", ResponseType: "document"}, Fields: []string{"id", "name"}},
				{RequestConfig: RequestConfig{URL: "/userdetails.php", ResponseType: "document"}, Assertion: map[string]string{"id": "params.id"}, Fields: []string{"uploaded", "downloaded", "ratio"}},
			},
			Selectors: map[string]FieldSelector{
				"id":         {Selector: []string{"a[href*='userdetails.php']"}, Attr: "href", Filters: []Filter{{Name: "querystring", Args: []any{"id"}}}},
				"name":       {Selector: []string{"a[href*='userdetails.php']"}},
				"uploaded":   {Selector: []string{"td.rowhead:contains('上传量') + td"}, Filters: []Filter{{Name: "parseSize"}}},
				"downloaded": {Selector: []string{"td.rowhead:contains('下载量') + td"}, Filters: []Filter{{Name: "parseSize"}}},
				"ratio":      {Selector: []string{"td.rowhead:contains('分享率') + td font", "td.rowhead:contains('分享率') + td"}},
			},
		},
	}
	get := func() UserInfo {
		t.Helper()
		d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})
		d.SetSiteDefinition(def)
		info, err := d.GetUserInfo(context.Background())
		require.NoError(t, err)
		return info
	}

	info := get()
	assert.Equal(t, parseSize("12.345 TB"), info.Uploaded)
	assert.Equal(t, parseSize("1.234 TB"), info.Downloaded)
	assert.InDelta(t, 10.004, info.Ratio, 0.0001)

	// 定义自己的写法取到了：照定义的
	extra = `<tr><td class="rowhead">上传量</td><td>2.000 TB</td></tr><tr><td class="rowhead">下载量</td><td>1.000 TB</td></tr>` +
		`<tr><td class="rowhead">分享率</td><td><font>2.000</font></td></tr>`
	info = get()
	assert.Equal(t, parseSize("2.000 TB"), info.Uploaded)
	assert.Equal(t, parseSize("1.000 TB"), info.Downloaded)
	assert.InDelta(t, 2.0, info.Ratio, 0.0001)

	// 「传输」一行里只有实际上传 / 下载：不拿它们当上传量、下载量
	extra = ""
	transfer = `<strong>实际上传量</strong>:  99.000 TB <strong>实际下载量</strong>:  88.000 GB`
	info = get()
	assert.Zero(t, info.Uploaded)
	assert.Zero(t, info.Downloaded)
}

// 详情页：免费且结束时间元素在、值解析不了时是 unknown 并记下原因；元素不在时有效性留空（Promotion 按零结束时间推出 unknown）
func TestNexusPHPDriver_GetTorrentDetail_DiscountEndValidity(t *testing.T) {
	pages := map[string]string{
		"1": `<h1><font class="free">免费</font><span title="2099-10-20 12:00:00">3天</span></h1>`,
		"2": `<h1><font class="free">免费</font><span title="3天2时">3天</span></h1>`,
		"3": `<h1><font class="free">免费</font></h1>`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html><body><input name="torrent_name" value="T` + id + `">` +
			`<input name="detail_torrent_id" value="` + id + `">` + pages[id] + `</body></html>`))
	}))
	defer server.Close()
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: server.URL, Cookie: "c=1"})

	before := time.Now()
	item, err := d.GetTorrentDetail(context.Background(), "1", "", "")
	require.NoError(t, err)
	assert.Empty(t, item.DiscountValidity)
	assert.Empty(t, item.DiscountErr)
	assert.Equal(t, FreeUntil, item.Promotion(time.Now()).Validity)
	assert.False(t, item.FetchedAt.Before(before), "详情是实时请求，FetchedAt 是取得的时间：%s", item.FetchedAt)
	assert.False(t, item.FetchedAt.After(time.Now()))

	item, err = d.GetTorrentDetail(context.Background(), "2", "", "")
	require.NoError(t, err)
	assert.Equal(t, DiscountFree, item.DiscountLevel)
	assert.True(t, item.DiscountEndTime.IsZero())
	assert.Equal(t, FreeUnknown, item.DiscountValidity)
	assert.Equal(t, "discountEndTime: 时间格式无法解析", item.DiscountErr)
	assert.Equal(t, FreeUnknown, item.Promotion(time.Now()).Validity)

	item, err = d.GetTorrentDetail(context.Background(), "3", "", "")
	require.NoError(t, err)
	assert.Empty(t, item.DiscountValidity)
	assert.Empty(t, item.DiscountErr)
	assert.Equal(t, FreeUnknown, item.Promotion(time.Now()).Validity, "没有结束时间不等于长期免费")
}

// 列表页：结束时间元素在、值解析不了时（且优惠图标里也取不到）是 unknown 并记下原因
func TestNexusPHPDriver_ParseSearch_DiscountEndUnparsable(t *testing.T) {
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://example.org", Cookie: "c=1"})
	row := func(id, cell string) string {
		return `<tr><td><img alt="Movie" /></td><td><a href="details.php?id=` + id + `">T` + id + `</a>` + cell +
			`</td><td></td><td><span>2024-01-01 00:00:00</span></td><td>1 GB</td><td>1</td><td>0</td><td>0</td></tr>`
	}
	free := `<img class="pro_free" src="pic/trans.gif" alt="Free" />`
	html := `<html><body><table class="torrents"><tbody><tr><td>Header</td></tr>` +
		row("1", free+`<span class="free_end_time" title="2099-10-20 12:00:00">3天</span>`) +
		row("2", free+`<span class="free_end_time">剩余 3天2时</span>`) +
		row("3", free) +
		row("4", `<img class="pro_free" src="pic/trans.gif" alt="Free" onmouseover="domTT_activate(this, event, 'content', '&lt;span title=&quot;2099-10-21 08:00:00&quot;&gt;1天&lt;/span&gt;', 'trail', false)" />`+
			`<span class="free_end_time">剩余 3天2时</span>`) +
		row("5", `<span class="free_end_time" title="不是时间">x</span>`) +
		row("6", `<img class="pro_free" src="pic/trans.gif" alt="Free" onmouseover="domTT_activate(this, event, 'content', '&lt;span title=&quot;2026-13-40 25:61:00&quot;&gt;1天&lt;/span&gt;', 'trail', false)" />`) +
		`</tbody></table></body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	require.NoError(t, err)

	items, err := driver.ParseSearch(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	require.Len(t, items, 6)

	// 只有优惠图标的提示里有时间、却解析不了：同样是 unknown 并记下原因
	assert.Equal(t, DiscountFree, items[5].DiscountLevel)
	assert.Equal(t, FreeUnknown, items[5].DiscountValidity)
	assert.Equal(t, "discountEndTime: 时间格式无法解析", items[5].DiscountErr)
	now := time.Now()

	assert.Equal(t, DiscountFree, items[0].DiscountLevel)
	assert.Empty(t, items[0].DiscountErr)
	assert.Equal(t, FreeUntil, items[0].Promotion(now).Validity)

	assert.Equal(t, DiscountFree, items[1].DiscountLevel)
	assert.True(t, items[1].DiscountEndTime.IsZero())
	assert.Equal(t, FreeUnknown, items[1].DiscountValidity)
	assert.Equal(t, "discountEndTime: 时间格式无法解析", items[1].DiscountErr)
	assert.Equal(t, FreeUnknown, items[1].Promotion(now).Validity)

	assert.Empty(t, items[2].DiscountValidity, "没有结束时间元素时不写有效性")
	assert.Empty(t, items[2].DiscountErr)
	assert.Equal(t, FreeUnknown, items[2].Promotion(now).Validity)

	// 元素里的值解析不了，但优惠图标的提示里有结束时间：用它，不算问题
	assert.False(t, items[3].DiscountEndTime.IsZero())
	assert.Empty(t, items[3].DiscountValidity)
	assert.Empty(t, items[3].DiscountErr)
	assert.Equal(t, FreeUntil, items[3].Promotion(now).Validity)

	// 没有优惠：结束时间无关，不记
	assert.Equal(t, DiscountNone, items[4].DiscountLevel)
	assert.Empty(t, items[4].DiscountErr)
	assert.Equal(t, FreeNotFree, items[4].Promotion(now).Validity)

	for _, it := range items {
		assert.True(t, it.FetchedAt.IsZero(), "搜索结果不写 FetchedAt")
	}
}

// 列表页的优惠结束时间不带时区，是站点显示的北京时间，和详情页一样按北京时间解析；
// 当成 UTC 会让结束时刻晚 8 小时，已经结束的免费在列表结果里看起来还有 8 小时
func TestNexusPHPDriver_ParseSearch_DiscountEndTimeIsCST(t *testing.T) {
	driver := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://example.org", Cookie: "c=1"})
	row := func(id, cell string) string {
		return `<tr><td><img alt="Movie" /></td><td><a href="details.php?id=` + id + `">T` + id + `</a>` + cell +
			`</td><td></td><td><span>2024-01-01 00:00:00</span></td><td>1 GB</td><td>1</td><td>0</td><td>0</td></tr>`
	}
	html := `<html><body><table class="torrents"><tbody><tr><td>Header</td></tr>` +
		row("1", `<img class="pro_free" src="pic/trans.gif" alt="Free" /><span class="free_end_time" title="2026-10-20 12:00:00">3天</span>`) +
		row("2", `<img class="pro_free" src="pic/trans.gif" alt="Free" onmouseover="domTT_activate(this, event, 'content', '&lt;span title=&quot;2026-10-21 08:30:00&quot;&gt;1天&lt;/span&gt;', 'trail', false)" />`) +
		row("3", `<img class="pro_free" src="pic/trans.gif" alt="Free" /><span class="free_end_time" title="2026-10-20T12:00:00Z">3天</span>`) +
		`</tbody></table></body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	require.NoError(t, err)

	items, err := driver.ParseSearch(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	require.Len(t, items, 3)
	assert.True(t, time.Date(2026, 10, 20, 12, 0, 0, 0, CSTLocation).Equal(items[0].DiscountEndTime), "got %s", items[0].DiscountEndTime.UTC())
	assert.True(t, time.Date(2026, 10, 21, 8, 30, 0, 0, CSTLocation).Equal(items[1].DiscountEndTime), "got %s", items[1].DiscountEndTime.UTC())
	// 带时区的写法照原样
	assert.True(t, time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC).Equal(items[2].DiscountEndTime), "got %s", items[2].DiscountEndTime.UTC())

	// 结束时刻是北京时间 2026-10-20 12:00：北京时间 13:00（UTC 05:00）时已经结束
	afterEnd := time.Date(2026, 10, 20, 5, 0, 0, 0, time.UTC)
	assert.Equal(t, FreeNotFree, items[0].Promotion(afterEnd).Validity)
}
