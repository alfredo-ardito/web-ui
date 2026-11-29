package models

import (
	"fmt"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/webtor-io/web-ui/services/tracksession"
	"golang.org/x/text/language"
)

type VideoStreamUserData struct {
	ResourceID     string
	ItemID         string
	SubtitleID     string
	AudioID        string
	AcceptLangTags []language.Tag
	// PreferredLang is the language a viewer without an account picked in
	// the player. Site-wide, not per resource; an account keeps its own in
	// the profile (see streamprefs).
	PreferredLang string
	// ResolvedLang is the viewer's preferred language as the stream job
	// resolved it (profile or session, then browser -- streamprefs). The
	// audio default and every language fallback match it before the raw
	// Accept-Language list, so audio and subtitles answer to one language.
	// "" where the job resolves none (an embed, the feature off): the
	// Accept-Language list alone decides, as it always did.
	ResolvedLang string
	// Carry is the track choice the viewer had on the PREVIOUS file when the
	// player moved on to this one (next episode, next track). Track ids are
	// per file, so what travels is the intent -- a language, an origin, "off"
	// -- and the picker resolves it against this file's tracks. It outranks
	// both this file's own saved choice and the language ladder: it is the
	// freshest thing the viewer said. nil on an ordinary start.
	Carry           *TrackCarry
	FallbackLangTag language.Tag
	Settings        *StreamSettings
	// DecodeRequest is the browser's HEVC passthrough declaration for this
	// start (Decode, "" = none) and, on a restart after a failed
	// passthrough, why it failed. From the request, never the session: an
	// account has several devices.
	DecodeRequest
}

func NewVideoStreamUserData(resourceID string, itemID string, settings *StreamSettings) *VideoStreamUserData {
	return &VideoStreamUserData{
		ResourceID:      resourceID,
		ItemID:          itemID,
		FallbackLangTag: language.English,
		Settings:        settings,
	}
}

func (s *VideoStreamUserData) FetchSessionData(c *gin.Context) {
	session := sessions.Default(c)
	var subtitleID, audioID string
	audioKey := s.makeKey(s.ResourceID, s.ItemID, "audio")
	subtitleKey := s.makeKey(s.ResourceID, s.ItemID, "subtitle")
	if session.Get(subtitleKey) != nil {
		subtitleID = session.Get(subtitleKey).(string)
	}
	if session.Get(audioKey) != nil {
		audioID = session.Get(audioKey).(string)
	}
	accept := c.GetHeader("Accept-Language")
	if s.Settings.UserLang != "" {
		accept = s.Settings.UserLang
	}
	tags, _, err := language.ParseAcceptLanguage(accept)
	if err != nil {
		tags = []language.Tag{language.English}
	}
	if v, ok := session.Get(PreferredLangSessionKey).(string); ok {
		s.PreferredLang = v
	}
	s.AudioID = audioID
	s.SubtitleID = subtitleID
	s.AcceptLangTags = tags
}

// PreferredLangSessionKey holds VideoStreamUserData.PreferredLang.
const PreferredLangSessionKey = "preferred_lang"

func (s *VideoStreamUserData) makeKey(resourceID string, itemID string, name string) string {
	return fmt.Sprintf("%v_%v_%v_id", resourceID, itemID, name)
}

func (s *VideoStreamUserData) UpdateSessionData(c *gin.Context) error {
	session := sessions.Default(c)
	audioKey := s.makeKey(s.ResourceID, s.ItemID, "audio")
	subtitleKey := s.makeKey(s.ResourceID, s.ItemID, "subtitle")
	if s.SubtitleID == "" {
		session.Delete(subtitleKey)
	} else {
		session.Set(subtitleKey, s.SubtitleID)
	}
	if s.AudioID == "" {
		session.Delete(audioKey)
	} else {
		session.Set(audioKey, s.AudioID)
	}
	session.Set(tracksession.OrderKey, tracksession.Touch(session.Get(tracksession.OrderKey), fmt.Sprintf("%s_%s", s.ResourceID, s.ItemID)))
	return session.Save()
}

type ExternalData struct {
	Poster string
	Tracks []ExternalTrack
}

type ExternalTrack struct {
	Src     string
	SrcLang string
	Label   string
	Default bool
}

// TrackCarry: see VideoStreamUserData.Carry.
type TrackCarry struct {
	AudioLang  string
	AudioLabel string
	// Subtitles: "" = say nothing about subtitles, "off", or "on".
	Subtitles        string
	SubtitleLang     string
	SubtitleProvider string
}

// Key is the part of a job's cache key this carry contributes: two starts of
// one file with different carried choices are different renders.
func (c *TrackCarry) Key() string {
	if c == nil {
		return ""
	}
	return c.AudioLang + "|" + c.AudioLabel + "|" + c.Subtitles + "|" + c.SubtitleLang + "|" + c.SubtitleProvider
}
