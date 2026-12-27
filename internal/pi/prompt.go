package pi

import (
	"fmt"
	"strings"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/fileurl"
	"github.com/afrase/nushi/internal/toolcall"
)

// image is an image as pi's prompt takes it: base64, with its type.
type image struct {
	Type     string `json:"type"`
	Data     string `json:"data"`
	MimeType string `json:"mimeType"`
}

// flatten turns a prompt into pi's message and images: a file becomes an
// `@path` mention, as in Pi's own editor (see mention), which the model reads with its
// tools; an embedded text is quoted.
func flatten(blocks []acp.ContentBlock) (string, []image) {
	var b strings.Builder
	var images []image
	prevText := false
	for _, block := range blocks {
		switch {
		case block.Text != nil:
			if prevText {
				b.WriteString("\n\n") // a text of its own: Nushi's note of a branch renamed, before the user's
			}
			b.WriteString(block.Text.Text)
		case block.ResourceLink != nil:
			uri := block.ResourceLink.URI
			if path, ok := fileurl.Path(uri); ok {
				uri = mention(path)
			}
			if b.Len() > 0 && !strings.HasSuffix(b.String(), " ") && !strings.HasSuffix(b.String(), "\n") {
				b.WriteByte(' ')
			}
			b.WriteString(uri)
		case block.Resource != nil && block.Resource.Resource.TextResourceContents != nil:
			r := block.Resource.Resource.TextResourceContents
			fmt.Fprintf(&b, "\n%s:\n%s\n", r.URI, toolcall.Fence(r.Text))
		case block.Image != nil:
			images = append(images, image{Type: "image", Data: block.Image.Data, MimeType: block.Image.MimeType})
		}
		prevText = block.Text != nil
	}
	return b.String(), images
}

// mention is a file's `@path` as Pi's editor writes it: quoted, `@"…"`,
// when the path has whitespace, so a path like ~/Library/Application
// Support/… (every phone upload's) reads as one.
func mention(path string) string {
	if strings.ContainsAny(path, " \t\n") {
		return `@"` + path + `"`
	}
	return "@" + path
}
