package api

import "errors"

// ErrSessionRequired indicates apiv2.monochrome.st returned HTTP 401 because a
// valid playback session token (?s=...) is missing or expired.
var ErrSessionRequired = errors.New("playback session missing or expired; open monochrome.st (6 → o) with the companion extension")
