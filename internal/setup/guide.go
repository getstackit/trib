package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io"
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

// MissingSkills returns the agent files that can be added to a project.
func MissingSkills(root string) ([]string, error) {
	top, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer top.Close()
	return missingSkills(top, io.Discard)
}

func missingSkills(top *os.Root, out io.Writer) ([]string, error) {
	var missing []string
	for _, name := range skillFiles {
		info, err := top.Lstat(name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			missing = append(missing, name)
		case err != nil:
			return nil, err
		default:
			if info.Mode().IsRegular() {
				have, err := top.ReadFile(name)
				if err != nil {
					return nil, err
				}
				if string(have) == skills.Trib {
					continue
				}
			}
			fmt.Fprintf(out, "%s differs from this version of trib's, so it stays as it is; trib skill prints this one\n", name)
		}
	}
	return missing, nil
}

// Plan holds the files that setup previews, writes and tries in a temporary index.
// Only the reviewed settings may replace an existing file.
type Plan struct {
	settings Settings
	Names    []string
	Files    map[string][]byte
}

func (s Settings) Plan(data []byte, agents []string) Plan {
	p := Plan{settings: s, Files: map[string][]byte{}}
	p.include(data, agents)
	return p
}

func (p *Plan) include(data []byte, agents []string) {
	if data != nil {
		p.add(p.settings.Name, data)
	}
	for _, name := range agents {
		p.add(name, []byte(skills.Trib))
	}
}

func (p *Plan) add(name string, data []byte) {
	p.Names = append(p.Names, name)
	p.Files[name] = data
}

func (p Plan) Apply() error {
	top, err := os.OpenRoot(p.settings.Root)
	if err != nil {
		return err
	}
	defer top.Close()
	for _, name := range p.Names {
		if name == p.settings.Name {
			err = p.settings.Save(p.Files[name])
		} else {
			err = create(top, name, p.Files[name])
		}
		if err != nil {
			return err
		}
	}
	return nil
}
