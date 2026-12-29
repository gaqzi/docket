package thread

import (
	"slices"

	"docket/internal/logline"
	"docket/internal/richtext"
	"docket/internal/thread/internal/cardtext"
)

// FilePaths gives the path of each file link the page makes of the texts of a
// call, each once, in the order the texts first name it; nil when there is none.
// project is the folder an absolute path must lie under. The briefing, the whys
// and the details' bodies are read as the page draws them, the rest as written.
func FilePaths(project string, posted logline.Posted) []string {
	var paths []string
	for _, text := range searchedTexts(posted) {
		for _, path := range richtext.Paths(project, text) {
			if !slices.Contains(paths, path) {
				paths = append(paths, path)
			}
		}
	}
	return paths
}

// searchedTexts returns the texts of the call that the page searches for paths,
// in the order it shows them.
func searchedTexts(posted logline.Posted) []string {
	docs := newRenderer().Render(cardtext.Line{}, postedTexts(posted))
	texts := richtext.SearchedTexts(docs.Briefing)
	for i, a := range posted.Asks {
		texts = append(texts, a.Question)
		texts = append(texts, a.Options...)
		texts = append(texts, a.Recommendation)
		texts = append(texts, richtext.SearchedTexts(docs.Asks[i].Why)...)
		for j, detail := range a.Details {
			texts = append(texts, detail.Title)
			texts = append(texts, richtext.SearchedTexts(docs.Asks[i].Details[j])...)
		}
	}
	return texts
}
