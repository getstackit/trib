package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/skills"
	"go.yaml.in/yaml/v3"
)

// Settings holds the exact contents reviewed by the user. The project file
// belongs to the checkout, while private settings belong to the clone.
type Settings struct {
	Root, Name string
	Data       []byte
}

func ReadSettings(root string, private bool) (Settings, error) {
	s := Settings{Root: root, Name: config.File}
	if private {
		s.Name = filepath.Join("trib", config.File)
	}
	top, err := os.OpenRoot(root)
	if err != nil {
		return s, err
	}
	defer top.Close()
	info, err := top.Lstat(s.Name)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if !info.Mode().IsRegular() {
		return s, fmt.Errorf("%s must be a regular file", s.Name)
	}
	s.Data, err = top.ReadFile(s.Name)
	return s, err
}

// Save refuses to overwrite edits made while setup was open. A nil draft
// removes only the private file, after explicit confirmation.
func (s Settings) Save(data []byte) error {
	now, err := ReadSettings(s.Root, s.Name != config.File)
	if err != nil {
		return err
	}
	if (s.Data == nil) != (now.Data == nil) || !bytes.Equal(s.Data, now.Data) {
		return fmt.Errorf("%s changed during setup, run trib init again", s.Name)
	}
	top, err := os.OpenRoot(s.Root)
	if err != nil {
		return err
	}
	defer top.Close()
	if data == nil {
		if s.Name == config.File {
			return errors.New("cannot remove project settings")
		}
		return top.Remove(s.Name)
	}
	if _, err := config.Parse(data); err != nil {
		return err
	}
	if s.Data == nil {
		if s.Name != config.File {
			return createMode(top, s.Name, data, 0o600)
		}
		return create(top, s.Name, data)
	}
	if bytes.Equal(data, s.Data) {
		return nil
	}
	return replace(top, s.Name, data)
}

// ReadDraft offers structured editing only when re-encoding is lossless.
// A custom file can still be reviewed or shared byte for byte.
func ReadDraft(data []byte) (Draft, bool, error) {
	var d Draft
	cfg, err := config.Parse(data)
	if err != nil {
		return d, false, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return d, false, err
	}
	from := map[string]string{}
	if len(doc.Content) > 0 {
		fields := doc.Content[0].Content
		for i := 0; i+1 < len(fields); i += 2 {
			if fields[i].Value != "checks" || fields[i+1].Kind != yaml.MappingNode {
				continue
			}
			nodes, source := fields[i+1].Content, ""
			for j := 0; j+1 < len(nodes); j += 2 {
				if comment, ok := strings.CutPrefix(nodes[j].HeadComment, "# From "); ok {
					source = strings.TrimSuffix(comment, ".")
				}
				from[nodes[j].Value] = source
			}
		}
	}
	for _, name := range cfg.Stages[0].Checks {
		c := cfg.Checks[name]
		d.Checks = append(d.Checks, Check{Name: name, Run: c.Run, Mise: c.Mise, From: from[name]})
	}
	out, err := d.YAML()
	return d, err == nil && bytes.Equal(data, out), nil
}

// MissingSkills lists just the agent files that can be added without
// replacing instructions the project already has.
func MissingSkills(root string) ([]string, error) {
	top, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer top.Close()
	var missing []string
	for _, name := range skillFiles {
		if _, err := top.Lstat(name); errors.Is(err, fs.ErrNotExist) {
			missing = append(missing, name)
		} else if err != nil {
			return nil, err
		}
	}
	return missing, nil
}

func AddSkills(root string, names []string) error {
	top, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer top.Close()
	for _, name := range names {
		if err := create(top, name, []byte(skills.Trib)); err != nil {
			return err
		}
	}
	return nil
}
