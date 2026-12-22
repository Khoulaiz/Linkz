// Package favicon finds the icons of web sites.
package favicon

import (
	"bytes"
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
	// maxLinks is how many icons named in a page are tried.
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
}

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
	icon    *Icon
	done    bool
	expires time.Time
}

// New returns a Finder without any icons.
func New(logger *slog.Logger) *Finder {
	return &Finder{logger: logger, slots: make(chan struct{}, maxLookups), sites: make(map[string]result)}
}

// Get returns the icon of the site that link belongs to, nil if it has none.
// It never waits: done is false while the icon is being looked up, which the
// first call for a site starts. The lookup goes on after ctx ends.
func (f *Finder) Get(ctx context.Context, link string) (icon *Icon, done bool) {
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
		return r.icon, r.done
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

// lookUp finds the icon of site and stores the result under key.
func (f *Finder) lookUp(ctx context.Context, key string, site *url.URL) {
	f.slots <- struct{}{}
	defer func() { <-f.slots }()
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()

	icon, err := find(ctx, site)
	ttl := foundTTL
	if err != nil {
		f.logger.Debug("no favicon", "site", key, "err", err)
		ttl = missingTTL
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sites[key] = result{icon: icon, done: true, expires: time.Now().Add(ttl)}
}

// find tries /favicon.ico first and then the icons the start page names.
func find(ctx context.Context, site *url.URL) (*Icon, error) {
	client := newClient(site.Hostname())
	defer client.CloseIdleConnections()

	icon, icoErr := fetchIcon(ctx, client, site.JoinPath("favicon.ico"))
	if icoErr == nil {
		return icon, nil
	}
	page, res, err := fetch(ctx, client, site, maxPage)
	if err != nil {
		return nil, errors.Join(icoErr, err)
	}
	// Relative to where redirects led.
	for _, u := range iconLinks(page, res.Request.URL) {
		if icon, err := fetchIcon(ctx, client, u); err == nil {
			return icon, nil
		}
	}
	return nil, errNoIcon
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
)

// iconLinks returns the first icons that page names, resolved against base;
// icons made for phones come last.
func iconLinks(page []byte, base *url.URL) []*url.URL {
	var icons, touch []*url.URL
	for _, tag := range linkTag.FindAllString(string(page), -1) {
		var rel, href string
		for _, m := range attr.FindAllStringSubmatch(tag, -1) {
			value := html.UnescapeString(m[2] + m[3] + m[4])
			switch strings.ToLower(m[1]) {
			case "rel":
				rel = strings.ToLower(value)
			case "href":
				href = strings.TrimSpace(value)
			}
		}
		u, err := base.Parse(href)
		if href == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		switch rels := strings.Fields(rel); {
		case slices.Contains(rels, "icon"):
			icons = append(icons, u)
		case slices.Contains(rels, "apple-touch-icon"):
			touch = append(touch, u)
		}
	}
	all := append(icons, touch...)
	return all[:min(len(all), maxLinks)]
}
