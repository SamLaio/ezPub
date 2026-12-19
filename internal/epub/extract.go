package epub

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"ezpub/internal/lang"

	"golang.org/x/net/html"
)

func ExtractText(path string) (string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer zr.Close()

	filesByName := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		filesByName[name] = f
	}

	var files []*zip.File
	navFiles := make(map[string]bool)
	for _, name := range spineTextFiles(filesByName, navFiles) {
		if f := filesByName[name]; f != nil {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		for _, f := range zr.File {
			name := filepath.ToSlash(f.Name)
			if !navFiles[name] && isTextDocument(name) && !isNonContentDocument(name) {
				files = append(files, f)
			}
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	}
	if len(files) == 0 {
		return "", fmt.Errorf(lang.ErrNoXHTMLText)
	}

	var out strings.Builder
	for _, f := range files {
		text, err := extractXHTMLText(f)
		if err != nil {
			return "", fmt.Errorf("%s: %w", f.Name, err)
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		out.WriteString(text)
		out.WriteString("\n\n")
	}
	if out.Len() == 0 {
		return "", fmt.Errorf(lang.ErrEmptyEPUBText)
	}
	return out.String(), nil
}

type containerRootfiles struct {
	Rootfiles []containerRootfile `xml:"rootfiles>rootfile"`
}

type containerRootfile struct {
	FullPath string `xml:"full-path,attr"`
}

type opfPackage struct {
	Manifest []opfItem    `xml:"manifest>item"`
	Spine    []opfItemref `xml:"spine>itemref"`
}

type opfItem struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

type opfItemref struct {
	IDRef  string `xml:"idref,attr"`
	Linear string `xml:"linear,attr"`
}

func spineTextFiles(filesByName map[string]*zip.File, navFiles map[string]bool) []string {
	opfName := rootfilePath(filesByName["META-INF/container.xml"])
	if opfName == "" {
		return nil
	}
	opfFile := filesByName[opfName]
	if opfFile == nil {
		return nil
	}
	pkg, err := readOPF(opfFile)
	if err != nil {
		return nil
	}
	opfDir := path.Dir(opfName)
	if opfDir == "." {
		opfDir = ""
	}
	items := make(map[string]opfItem, len(pkg.Manifest))
	for _, item := range pkg.Manifest {
		items[item.ID] = item
		if isNavItem(item) {
			navFiles[cleanZipPath(path.Join(opfDir, item.Href))] = true
		}
	}
	var ordered []string
	seen := map[string]bool{}
	for _, itemref := range pkg.Spine {
		item := items[itemref.IDRef]
		if item.Href == "" || strings.EqualFold(itemref.Linear, "no") {
			continue
		}
		if isNavItem(item) || !isXHTMLManifestItem(item) {
			continue
		}
		name := cleanZipPath(path.Join(opfDir, item.Href))
		if navFiles[name] || name == "" || filesByName[name] == nil || seen[name] || isNonContentDocument(name) {
			continue
		}
		ordered = append(ordered, name)
		seen[name] = true
	}
	return ordered
}

func rootfilePath(f *zip.File) string {
	if f == nil {
		return ""
	}
	rc, err := f.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return ""
	}
	var c containerRootfiles
	if err := xml.Unmarshal(data, &c); err != nil {
		return ""
	}
	for _, rootfile := range c.Rootfiles {
		if rootfile.FullPath != "" {
			return cleanZipPath(rootfile.FullPath)
		}
	}
	return ""
}

func readOPF(f *zip.File) (opfPackage, error) {
	rc, err := f.Open()
	if err != nil {
		return opfPackage{}, err
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return opfPackage{}, err
	}
	var pkg opfPackage
	return pkg, xml.Unmarshal(data, &pkg)
}

func cleanZipPath(name string) string {
	name = strings.TrimSpace(filepath.ToSlash(name))
	if name == "" {
		return ""
	}
	base, _, _ := strings.Cut(name, "#")
	if decoded, err := url.PathUnescape(base); err == nil {
		base = decoded
	}
	return strings.TrimPrefix(path.Clean(base), "./")
}

func isNavItem(item opfItem) bool {
	props := strings.Fields(strings.ToLower(item.Properties))
	for _, prop := range props {
		if prop == "nav" {
			return true
		}
	}
	return false
}

func isXHTMLManifestItem(item opfItem) bool {
	mediaType := strings.ToLower(strings.TrimSpace(item.MediaType))
	return mediaType == "application/xhtml+xml" || mediaType == "text/html" || isTextDocument(item.Href)
}

func isTextDocument(name string) bool {
	ext := strings.ToLower(path.Ext(cleanZipPath(name)))
	return ext == ".xhtml" || ext == ".html" || ext == ".htm"
}

func isNonContentDocument(name string) bool {
	base := strings.ToLower(path.Base(cleanZipPath(name)))
	if !isTextDocument(base) {
		return false
	}
	switch strings.TrimSuffix(base, path.Ext(base)) {
	case "cover", "nav", "toc", "book-toc":
		return true
	}
	return false
}

func extractXHTMLText(f *zip.File) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()

	var input io.Reader = rc
	z := chapterTokenizer(input)
	var out strings.Builder
	// HTML may omit body. Discard any prologue if an explicit body appears.
	inBody, seenBody, space := true, false, false
	var pre, breaks int
	var hidden []string

	// Delay separators until content arrives. Block boundaries share a line
	// break, explicit breaks accumulate, and preformatted text stays literal.
	boundary := func() {
		space = false
		if breaks == 0 && out.Len() > 0 && !strings.HasSuffix(out.String(), "\n") {
			breaks = 1
		}
	}
	write := func(s string) {
		for _, r := range s {
			if pre == 0 && strings.ContainsRune(" \t\n\r\f\u00a0", r) {
				space = breaks == 0 && out.Len() > 0 && !strings.HasSuffix(out.String(), "\n")
				continue
			}
			for breaks > 0 {
				out.WriteByte('\n')
				breaks--
			}
			if space {
				out.WriteByte(' ')
				space = false
			}
			out.WriteRune(r)
		}
	}
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if err := z.Err(); err != io.EOF {
				return "", err
			}
			return out.String(), nil
		}
		if kind == html.TextToken {
			if inBody && len(hidden) == 0 {
				write(z.Token().Data)
			}
			continue
		}
		if kind != html.StartTagToken && kind != html.EndTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		name := t.Data
		if _, suffix, ok := strings.Cut(name, ":"); ok {
			name = suffix
		}
		end := kind == html.EndTagToken
		self := kind == html.SelfClosingTagToken
		if self {
			z.NextIsNotRawText()
		}
		// Take back any read-ahead before switching to raw script scanning.
		if name == "script" && !end && !self {
			input, err = afterScript(io.MultiReader(bytes.NewReader(z.Buffered()), input), t.Data)
			if err != nil {
				return "", err
			}
			z = chapterTokenizer(input)
			continue
		}
		if !end && len(hidden) == 1 && hidden[0] == "head" && (name == "body" || isTextBlock(name)) {
			hidden = nil
		}
		switch name {
		case "head", "title", "script", "style", "template", "nav":
			if end {
				// An outer closing tag also ends unclosed hidden children.
				for i := len(hidden) - 1; i >= 0; i-- {
					if hidden[i] == name {
						hidden = hidden[:i]
						break
					}
				}
			} else {
				if name == "nav" && inBody && len(hidden) == 0 {
					boundary()
				}
				if !self {
					hidden = append(hidden, name)
				}
			}
			continue
		}
		if len(hidden) != 0 {
			continue
		}
		if name == "body" {
			if !end && !seenBody {
				out.Reset()
				pre, breaks, space, seenBody = 0, 0, false, true
			}
			inBody = !end && !self
			continue
		}
		if !inBody {
			continue
		}
		if isTextBlock(name) {
			boundary()
		}
		if end {
			if name == "pre" && pre > 0 {
				pre--
			}
			continue
		}
		switch name {
		case "pre":
			if !self {
				pre++
			}
		case "br":
			space = false
			if pre > 0 {
				write("\n")
			} else if out.Len() > 0 {
				breaks++
			}
		case "img":
			for _, a := range t.Attr {
				if a.Key == "alt" && strings.TrimSpace(a.Val) != "" {
					write(a.Val)
					break
				}
			}
		}
	}
}

func chapterTokenizer(r io.Reader) *html.Tokenizer {
	z := html.NewTokenizer(r)
	z.AllowCDATA(true)
	z.SetMaxBuf(16 << 20)
	return z
}

// Scan raw bytes so a JS comparison cannot consume the next tag. Only
// infer a missing end tag outside strings and comments, after a statement.
// Slash expressions and template literals disable this heuristic because
// their contents may themselves look like markup.
func afterScript(input io.Reader, name string) (io.Reader, error) {
	r := bufio.NewReader(input)
	var quote, last byte
	var regexClass bool
	const keyword = "return"
	var matched int
	var afterReturn bool
	var lineComment, blockComment, newline, ambiguous bool
	for {
		c, err := r.ReadByte()
		if err == io.EOF {
			return nil, fmt.Errorf(lang.ErrUnclosedScript, name)
		}
		if err != nil {
			return nil, err
		}
		// HTML end tags still terminate scripts inside JS comments.
		if c == '<' && quote == 0 {
			boundary := !lineComment && !blockComment && !ambiguous && (last == 0 || last == ';' || last == '}' || newline && last == ')')
			if tail, err := scriptTag(r, input, name, boundary); tail != nil || err != nil {
				return tail, err
			}
		}
		if lineComment {
			if c == '\n' || c == '\r' {
				lineComment = false
				newline = true
			}
			continue
		}
		if blockComment {
			if c == '*' && consumeByte(r, '/') {
				blockComment = false
			}
			continue
		}
		if quote != 0 {
			if c == '\\' {
				if _, err := r.ReadByte(); err != nil && err != io.EOF {
					return nil, err
				}
			} else if quote == '/' && (c == '[' || c == ']') {
				regexClass = c == '['
			} else if c == quote && !regexClass {
				quote = 0
			}
			continue
		}
		// Match only a standalone return, never myreturn or obj.return.
		// Keep its context across whitespace and comments without buffering identifiers.
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '$' || c >= 128 {
			if matched >= 0 && matched < len(keyword) && c == keyword[matched] && last != '.' {
				matched++
			} else {
				matched = -1
			}
			afterReturn = matched == len(keyword)
			last, newline = c, false
			continue
		}
		matched = 0
		switch c {
		case ' ', '\t', '\f':
			continue
		case '\r', '\n':
			newline = true
			continue
		case '"', '\'':
			quote = c
		case '`':
			quote = c
			ambiguous = true
		case '/':
			if consumeByte(r, '/') {
				lineComment = true
				continue
			}
			if consumeByte(r, '*') {
				blockComment = true
				continue
			}
			if afterReturn || last == 0 || strings.ContainsRune(";=(:,![?&|", rune(last)) {
				quote = '/'
			}
			ambiguous = true
		}
		afterReturn = false
		last = c
		newline = false
	}
}

// The opening '<' has already been consumed. A nil reader and nil error
// mean this was script content, so the caller should keep scanning.
func scriptTag(r *bufio.Reader, input io.Reader, name string, boundary bool) (io.Reader, error) {
	next, err := r.Peek(1)
	if err != nil && err != io.EOF {
		return nil, err
	}
	if !boundary && (len(next) == 0 || next[0] != '/') {
		return nil, nil
	}
	ahead, err := r.Peek(r.Size())
	if err != nil && err != io.EOF {
		return nil, err
	}
	closeName := []byte("/" + name)
	if len(ahead) >= len(closeName) && bytes.EqualFold(ahead[:len(closeName)], closeName) {
		suffix := ahead[len(closeName):]
		if len(suffix) == 0 || bytes.IndexByte([]byte(" \t\r\n\f>"), suffix[0]) >= 0 {
			i := bytes.IndexByte(suffix, '>')
			if i < 0 || len(bytes.TrimSpace(suffix[:i])) != 0 {
				return nil, fmt.Errorf(lang.ErrUnclosedScript, name)
			}
			r.Discard(len(closeName) + i + 1)
			rest, _ := r.Peek(r.Buffered())
			return io.MultiReader(bytes.NewReader(rest), input), nil
		}
	}
	if !boundary || !resumesBody(ahead) {
		return nil, nil
	}
	// Require XHTML syntax for inferred boundaries. A name alone also
	// matches comparisons such as "x <p && b > c".
	dec := xml.NewDecoder(io.MultiReader(strings.NewReader("<"), bytes.NewReader(ahead)))
	if _, err := dec.RawToken(); err == nil {
		return io.MultiReader(strings.NewReader("<"), bytes.NewReader(ahead), input), nil
	}
	if len(ahead) == r.Size() && (bytes.IndexByte(ahead, '>') < 0 || dec.InputOffset() >= int64(len(ahead))) {
		return nil, fmt.Errorf(lang.ErrUnclosedScript, name)
	}
	return nil, nil
}

func consumeByte(r *bufio.Reader, want byte) bool {
	b, _ := r.Peek(1)
	if len(b) == 0 || b[0] != want {
		return false
	}
	r.Discard(1)
	return true
}

func resumesBody(tag []byte) bool {
	if i := bytes.IndexAny(tag, " \t\r\n\f>"); i >= 0 {
		tag = tag[:i]
	}
	name := strings.ToLower(string(tag))
	end := strings.HasPrefix(name, "/")
	if _, local, ok := strings.Cut(name, ":"); ok {
		name = local
	}
	if end {
		return strings.TrimPrefix(name, "/") == "head"
	}
	return name == "body" || isTextBlock(name)
}

func isTextBlock(name string) bool {
	switch name {
	case "address", "article", "aside", "blockquote", "caption", "dd", "details", "summary", "div", "dl", "dt", "figure", "figcaption", "footer", "header", "h1", "h2", "h3", "h4", "h5", "h6", "hr", "li", "main", "ol", "p", "pre", "section", "table", "td", "th", "tr", "ul":
		return true
	}
	return false
}
