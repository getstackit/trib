package cli

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/config"
)

// buildsImage finds the commands that build a target of a Dockerfile.
var (
	buildsImage = regexp.MustCompile(`\b(docker (buildx |image )?build|buildctl\b.*\bbuild|podman build)\b`)
	dockerfile  = regexp.MustCompile(`(?:^|\s)(?:-f|--file)[ =](\S+)`)
	fromImage   = regexp.MustCompile(`(?im)^FROM\s+(?:--\S+\s+)*(\S+)(?:\s+AS\s+(\S+))?`)
)

// checkAdvice says what in trib.yaml's checks goes wrong later without an error. read returns a
// file of the project, or nothing if it isn't there.
func checkAdvice(checks map[string]config.Check, read func(name string) string) (advice []string) {
	add := func(line string) {
		if !slices.Contains(advice, line) {
			advice = append(advice, line)
		}
	}
	for _, check := range slices.Sorted(maps.Keys(checks)) {
		c := checks[check]
		if !buildsImage.MatchString(c.Run) {
			continue
		}
		name := "Dockerfile"
		if m := dockerfile.FindStringSubmatch(c.Run); m != nil {
			name = m[1]
		}
		for _, image := range looseImages(read(name)) {
			add(name + " uses " + image + " without a digest. A pass counts for good, even when that tag moves. Name it with @sha256:...")
		}
		if read(name) != "" && !slices.ContainsFunc(strings.Fields(read(".dockerignore")), func(line string) bool {
			return strings.Trim(line, "/") == ".git"
		}) {
			add("Add .git to .dockerignore, or every commit looks like a change to Docker, and the check runs again.")
		}
	}
	return advice
}

// looseImages lists the images that a Dockerfile starts from by a name that can move.
func looseImages(text string) (images []string) {
	stages := []string{"scratch"}
	for _, m := range fromImage.FindAllStringSubmatch(text, -1) {
		// A variable can have the digest.
		if image := m[1]; !strings.Contains(image, "@") && !strings.Contains(image, "$") && !slices.Contains(stages, strings.ToLower(image)) {
			images = append(images, image)
		}
		if m[2] != "" {
			stages = append(stages, strings.ToLower(m[2]))
		}
	}
	return images
}
