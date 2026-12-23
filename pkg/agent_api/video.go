package api

import "strings"

// VideoData is a video clip carried in a message's Images slice, distinguished
// from images by a video/* MIME type (see IsVideoMIME). The seed core Message
// type has no Videos field, so video rides the existing multimodal plumbing
// (tool delivery, user-only wire guard) and is translated to a video_url
// content part at the provider boundary.
type VideoData = ImageData

// VideoMIMEByExtension maps accepted clip extensions to MIME types.
var VideoMIMEByExtension = map[string]string{
	".mp4":  "video/mp4",
	".mov":  "video/quicktime",
	".webm": "video/webm",
}

// IsVideoExtension reports whether path names an accepted video attachment.
func IsVideoExtension(path string) bool {
	ext := strings.ToLower(path)
	for i := len(ext) - 1; i >= 0; i-- {
		if ext[i] == '.' {
			_, ok := VideoMIMEByExtension[ext[i:]]
			return ok
		}
		if ext[i] == '/' {
			return false
		}
	}
	return false
}

// VideoMIMEForPath returns the MIME type for an accepted video path, or "".
func VideoMIMEForPath(path string) string {
	ext := strings.ToLower(path)
	for i := len(ext) - 1; i >= 0; i-- {
		if ext[i] == '.' {
			return VideoMIMEByExtension[ext[i:]]
		}
		if ext[i] == '/' {
			return ""
		}
	}
	return ""
}

// IsVideoMIME reports whether a MIME type denotes video input.
func IsVideoMIME(mime string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(mime)), "video/")
}

// MessagesHaveVideos reports whether any message carries video parts.
func MessagesHaveVideos(messages []Message) bool {
	for i := range messages {
		for _, img := range messages[i].Images {
			if IsVideoMIME(img.Type) {
				return true
			}
		}
	}
	return false
}

// StripVideosWithNote removes video parts, keeping images, and notes the
// withholding in the message text.
func StripVideosWithNote(messages []Message) []Message {
	out := make([]Message, len(messages))
	copy(out, messages)
	for i := range out {
		if !hasVideoParts(out[i].Images) {
			continue
		}
		kept := out[i].Images[:0:0]
		for _, img := range out[i].Images {
			if !IsVideoMIME(img.Type) {
				kept = append(kept, img)
			}
		}
		out[i].Images = kept
		note := "\n\n[video content withheld: this model declined video input]"
		if !strings.Contains(out[i].Content, note) {
			out[i].Content += note
		}
	}
	return out
}

func hasVideoParts(images []ImageData) bool {
	for _, img := range images {
		if IsVideoMIME(img.Type) {
			return true
		}
	}
	return false
}

// VideoCapableClient is implemented by clients that can accept video input.
// Optional: absence means video is not supported.
type VideoCapableClient interface {
	SupportsVideo() bool
}

// SupportsVideo reports whether client accepts video input.
func SupportsVideo(c ClientInterface) bool {
	if c == nil {
		return false
	}
	if v, ok := c.(VideoCapableClient); ok {
		return v.SupportsVideo()
	}
	return false
}
