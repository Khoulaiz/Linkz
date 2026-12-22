// Package favicon finds the icons of web sites.
package favicon

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	// lookupTimeout bounds one lookup with all its requests.
	lookupTimeout = 15 * time.Second
	dialTimeout   = 5 * time.Second
	// maxLookups is how many lookups run at the same time.
	maxLookups = 8
	// maxLinks is how many icons named in a page are tried for each theme.
	maxLinks = 3
	maxIcon  = 256 << 10
	// maxPage is how much of a page is searched; the icons are in its head.
	maxPage = 256 << 10
	// maxCached is for how many sites the result is kept in memory.
	maxCached = 1000
	foundTTL  = 24 * time.Hour
	// missingTTL is short: the computer may just have been offline.
	missingTTL = 10 * time.Minute

	userAgent = "Mozilla/5.0 (compatible; Linkz)"
)

var (
	errNotAnIcon = errors.New("not an icon")
	errNoIcon    = errors.New("no icon found")
	// errPrivate is returned when a site leads to another computer in the
	// local network, or to this one.
	errPrivate = errors.New("refused: address is not public")
)

// Icon is an image file.
type Icon struct {
	// Type is the media type, such as image/png.
	Type string
	Data []byte
	// Dark tells that the icon is made for a dark background. Any other icon
	// may be black, so it needs a light one.
	Dark bool
}

// icons are the icons of a site for the light and the dark theme; often both
// are the same, and either is nil if there is none.
type icons struct{ light, dark *Icon }

// Finder looks up icons in the background and keeps them in memory. It is
// safe for concurrent use.
type Finder struct {
	logger *slog.Logger
	slots  chan struct{} // holds one element per running lookup

	mu    sync.Mutex // guards sites
	sites map[string]result
}

// result is what is known about a site; done is false during the lookup.
type result struct {
	icons   icons
	done    bool
	expires time.Time
}

// New returns a Finder without any icons.
func New(logger *slog.Logger) *Finder {
	return &Finder{logger: logger, slots: make(chan struct{}, maxLookups), sites: make(map[string]result)}
}

// Get returns the icon of the site that link belongs to for the dark or the
// light theme, nil if it has none.
// It never waits: done is false while the icon is being looked up, which the
// first call for a site starts. The lookup goes on after ctx ends.
func (f *Finder) Get(ctx context.Context, link string, dark bool) (icon *Icon, done bool) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, true
	}
	// Without the user name, password and path of the bookmark.
	site := &url.URL{Scheme: u.Scheme, Host: strings.ToLower(u.Host), Path: "/"}
	key := site.String()

	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.sites[key]
	if ok && (!r.done || time.Now().Before(r.expires)) {
		if dark {
			return r.icons.dark, r.done
		}
		return r.icons.light, r.done
	}
	if !ok && len(f.sites) >= maxCached {
		for k, old := range f.sites { // drops any one that is not in use
			if old.done {
				delete(f.sites, k)
				break
			}
		}
	}
	f.sites[key] = result{}
	// Ends after lookupTimeout at the latest, once it got one of the slots,
	// which are freed the same way.
	go f.lookUp(context.WithoutCancel(ctx), key, site)
	return nil, false
}

// lookUp finds the icons of site and stores the result under key.
func (f *Finder) lookUp(ctx context.Context, key string, site *url.URL) {
	f.slots <- struct{}{}
	defer func() { <-f.slots }()
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()

	found, err := find(ctx, site)
	ttl := foundTTL
	if err != nil {
		f.logger.Debug("no favicon", "site", key, "err", err)
		ttl = missingTTL
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sites[key] = result{icons: found, done: true, expires: time.Now().Add(ttl)}
}

// find prefers the icons that the start page names for the light and the dark
// theme, then /favicon.ico, then the other icons the page names. The page has
// to be read in any case, to know whether there are icons for a theme.
func find(ctx context.Context, site *url.URL) (icons, error) {
	client := newClient(site.Hostname())
	defer client.CloseIdleConnections()

	var links []link
	page, res, pageErr := fetch(ctx, client, site, maxPage)
	if pageErr == nil {
		links = iconLinks(page, res.Request.URL) // relative to where redirects led
	}
	found := icons{light: firstIcon(ctx, client, links, "light"), dark: firstIcon(ctx, client, links, "dark")}
	if found.dark != nil {
		found.dark.Dark = true
	}
	if found.light != nil && found.dark != nil {
		return found, nil
	}
	plain, icoErr := fetchIcon(ctx, client, site.JoinPath("favicon.ico"))
	if icoErr != nil {
		plain = firstIcon(ctx, client, links, "")
	}
	// A light icon still works in the dark theme (see Icon.Dark), but not the
	// other way round.
	found.light = cmp.Or(found.light, plain)
	found.dark = cmp.Or(found.dark, plain, found.light)
	if found.light == nil && found.dark == nil {
		return found, errors.Join(errNoIcon, pageErr, icoErr)
	}
	return found, nil
}

// firstIcon returns the first of the links for theme that leads to an icon,
// or nil.
func firstIcon(ctx context.Context, client *http.Client, links []link, theme string) *Icon {
	tries := 0
	for _, l := range links {
		if l.theme != theme || tries == maxLinks {
			continue
		}
		tries++
		if icon, err := fetchIcon(ctx, client, l.url); err == nil {
			return icon
		}
	}
	return nil
}

// newClient returns a client for looking up the icon of host. The user
// bookmarked host, so it may be in the local network. Other hosts, which a
// page or a redirect names, must be public: a web site must not make this
// computer send requests into the local network.
func newClient(host string) *http.Client {
	direct := &net.Dialer{Timeout: dialTimeout}
	// Control sees the resolved address, so a public name for a private
	// address does not get around it.
	public := &net.Dialer{Timeout: dialTimeout, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return fmt.Errorf("dial %s: %w", address, err)
		}
		if !isPublic(ap.Addr()) {
			return errPrivate
		}
		return nil
	}}
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if h, _, err := net.SplitHostPort(addr); err == nil && strings.EqualFold(h, host) {
				return direct.DialContext(ctx, network, addr)
			}
			return public.DialContext(ctx, network, addr)
		},
		ForceAttemptHTTP2: true,
	}}
}

// sharedNet is used by providers and VPNs for private addresses (RFC 6598).
var sharedNet = netip.MustParsePrefix("100.64.0.0/10")

func isPublic(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !sharedNet.Contains(a)
}

// fetch returns up to limit bytes of u; the body of the response is closed.
func fetch(ctx context.Context, client *http.Client, u *url.URL, limit int64) ([]byte, *http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch %s: %w", u, err)
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch: %w", err)
	}
	defer res.Body.Close() // only read from
	if res.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("fetch %s: status %s", u, res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit))
	if err != nil {
		return nil, nil, fmt.Errorf("fetch %s: %w", u, err)
	}
	return data, res, nil
}

// fetchIcon returns the image at u. It looks at the data, as sites answer
// with a web page or a wrong type.
func fetchIcon(ctx context.Context, client *http.Client, u *url.URL) (*Icon, error) {
	data, res, err := fetch(ctx, client, u, maxIcon+1)
	if err != nil {
		return nil, err
	}
	if len(data) > maxIcon {
		return nil, fmt.Errorf("%w: %s is too large", errNotAnIcon, u)
	}
	if t := http.DetectContentType(data); strings.HasPrefix(t, "image/") {
		return &Icon{Type: t, Data: data}, nil
	}
	const svg = "image/svg+xml" // text, so not detected
	if t, _, err := mime.ParseMediaType(res.Header.Get("Content-Type")); err == nil && t == svg && bytes.Contains(data, []byte("<svg")) {
		return &Icon{Type: svg, Data: data}, nil
	}
	return nil, fmt.Errorf("%w: %s", errNotAnIcon, u)
}

var (
	linkTag = regexp.MustCompile(`(?i)<link\s[^>]*>`)
	attr    = regexp.MustCompile(`([^\s"'<>/=]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	scheme  = regexp.MustCompile(`(?i)prefers-color-scheme\s*:\s*(light|dark)`)
	size    = regexp.MustCompile(`^\s*(\d{1,4})[xX]`)
)

// link is an icon that a page names.
type link struct {
	url   *url.URL
	theme string // light, dark or "" for any
	rank  int    // the lower, the better
}

// iconLinks returns the icons that page names, resolved against base, the
// best ones first.
func iconLinks(page []byte, base *url.URL) []link {
	var links []link
	for _, tag := range linkTag.FindAllString(string(page), -1) {
		attrs := make(map[string]string)
		for _, m := range attr.FindAllStringSubmatch(tag, -1) {
			attrs[strings.ToLower(m[1])] = html.UnescapeString(m[2] + m[3] + m[4])
		}
		rels := strings.Fields(strings.ToLower(attrs["rel"]))
		touch := slices.Contains(rels, "apple-touch-icon")
		if !touch && !slices.Contains(rels, "icon") {
			continue
		}
		href := strings.TrimSpace(attrs["href"])
		u, err := base.Parse(href)
		if href == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		l := link{url: u, rank: rank(attrs["sizes"], touch)}
		if m := scheme.FindStringSubmatch(attrs["media"]); m != nil {
			l.theme = strings.ToLower(m[1])
		}
		links = append(links, l)
	}
	slices.SortStableFunc(links, func(a, b link) int { return cmp.Compare(a.rank, b.rank) })
	return links
}

// rank prefers the smallest icon that is sharp on every screen: 32 pixels, as
// it is shown with 16 to 20. Smaller ones come after that, the largest first,
// and icons made for phones last.
func rank(sizes string, touch bool) int {
	const smaller, phone = 10_000, 20_000 // more than any size
	if touch {
		return phone
	}
	m := size.FindStringSubmatch(sizes)
	if m == nil {
		return 32 // not given, or "any" for SVG
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return smaller
	}
	if n < 32 {
		return smaller - n
	}
	return n
}
