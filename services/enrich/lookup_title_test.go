package enrich

import (
	"context"
	"testing"

	"github.com/webtor-io/web-ui/models"
)

// A new release with a title but no poster (OMDB "Poster":"N/A") is a miss
// for the poster proxy, but a hit for a watchlist card.
func TestLookupTitleByVideoID_AcceptsMissingPoster(t *testing.T) {
	const id = "tt38773219"
	bare := &fakeMapper{name: "OMDB", byID: map[string]*models.VideoMetadata{id: {VideoID: id, Title: "Ebenezer"}}}
	en := &Enricher{mappers: []MetadataMapper{bare}}
	ctx := context.Background()

	if md, _ := en.LookupByVideoID(ctx, id, models.ContentTypeMovie); md != nil {
		t.Errorf("LookupByVideoID returned %+v for a poster-less result, want nil", md)
	}
	md, err := en.LookupTitleByVideoID(ctx, id, models.ContentTypeMovie)
	if err != nil || md == nil || md.Title != "Ebenezer" {
		t.Fatalf("LookupTitleByVideoID = %+v, %v; want the title-only result", md, err)
	}

	// A later mapper with a poster still wins over the bare one.
	full := &fakeMapper{name: "TMDB", byID: map[string]*models.VideoMetadata{id: {VideoID: id, Title: "Ebenezer", PosterURL: "https://p/x.jpg"}}}
	en = &Enricher{mappers: []MetadataMapper{bare, full}}
	if md, _ := en.LookupTitleByVideoID(ctx, id, models.ContentTypeMovie); md == nil || md.PosterURL == "" {
		t.Errorf("expected the result with a poster, got %+v", md)
	}
}

type typedMapper struct {
	fakeMapper
	t models.ContentType
}

func (m *typedMapper) TypeByID(_ context.Context, _ string) (models.ContentType, error) {
	return m.t, nil
}

// A catalog can list a series as a movie; the mappers know better.
func TestResolveContentType(t *testing.T) {
	ctx := context.Background()
	en := &Enricher{mappers: []MetadataMapper{&fakeMapper{name: "none"}, &typedMapper{fakeMapper{name: "OMDB"}, models.ContentTypeSeries}}}
	if got := en.ResolveContentType(ctx, "tt8014982", models.ContentTypeMovie); got != models.ContentTypeSeries {
		t.Errorf("got %q, want series", got)
	}
	en = &Enricher{mappers: []MetadataMapper{&fakeMapper{name: "none"}}}
	if got := en.ResolveContentType(ctx, "tt1", models.ContentTypeMovie); got != models.ContentTypeMovie {
		t.Errorf("with no opinion got %q, want the requested movie", got)
	}
}
