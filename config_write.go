package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"
)

func renderAppBlock(app AppConfig, indent int) string {
	var b strings.Builder
	prefix := strings.Repeat(" ", indent) + "- "
	for _, f := range [][2]string{
		{"name", app.Name},
		{"repo", app.Repo},
		{"release_type", app.ReleaseType},
		{"asset_mask", app.AssetMask},
		{"download_dir", app.DownloadDir},
	} {
		if f[1] == "" {
			continue
		}
		v := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(f[1])
		fmt.Fprintf(&b, "%s%s: \"%s\"\n", prefix, f[0], v)
		prefix = strings.Repeat(" ", indent+2)
	}
	return b.String()
}

// insertApps appends apps to the top-level apps list by text insertion, so comments survive.
func insertApps(content []byte, apps []AppConfig) ([]byte, error) {
	var old GlobalConfig
	if err := yaml.Unmarshal(content, &old); err != nil {
		return nil, fmt.Errorf("cannot safely add to config: %w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, fmt.Errorf("cannot safely add to config: %w", err)
	}

	text := string(content)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if text == "" {
		lines = nil
	}

	var keyNode, valNode *yaml.Node
	nextLine := 0
	if len(doc.Content) > 0 {
		root := doc.Content[0]
		if root.Kind != yaml.MappingNode {
			return nil, errors.New("cannot safely add to config: top level is not a mapping")
		}
		for i := 0; i+1 < len(root.Content); i += 2 {
			if root.Content[i].Value == "apps" {
				keyNode, valNode = root.Content[i], root.Content[i+1]
				if i+2 < len(root.Content) {
					nextLine = root.Content[i+2].Line
				}
				break
			}
		}
	}

	var out []string
	if keyNode == nil {
		out = append(lines, "apps:")
		for _, app := range apps {
			out = append(out, strings.TrimSuffix(renderAppBlock(app, 2), "\n"))
		}
	} else {
		indent := 2
		if valNode.Kind == yaml.SequenceNode && len(valNode.Content) > 0 {
			indent = valNode.Content[0].Column - 1 - 2
		} else {
			comment := ""
			if i := strings.Index(lines[keyNode.Line-1], " #"); i >= 0 {
				comment = lines[keyNode.Line-1][i:]
			}
			lines[keyNode.Line-1] = "apps:" + comment
		}
		end := len(lines)
		if nextLine > 0 {
			end = nextLine - 1
		}
		for end > keyNode.Line && strings.TrimSpace(lines[end-1]) == "" {
			end--
		}
		out = append(out, lines[:end]...)
		for _, app := range apps {
			out = append(out, strings.TrimSuffix(renderAppBlock(app, indent), "\n"))
		}
		out = append(out, lines[end:]...)
	}
	result := []byte(strings.Join(out, "\n") + "\n")

	var got GlobalConfig
	if err := yaml.Unmarshal(result, &got); err != nil {
		return nil, fmt.Errorf("cannot safely add to config: %w", err)
	}
	if len(got.Apps) != len(old.Apps)+len(apps) {
		return nil, fmt.Errorf("cannot safely add to config: expected %d apps, got %d", len(old.Apps)+len(apps), len(got.Apps))
	}
	rest, oldRest := got, old
	rest.Apps, oldRest.Apps = nil, nil
	if !reflect.DeepEqual(rest, oldRest) || len(old.Apps) > 0 && !reflect.DeepEqual(got.Apps[:len(old.Apps)], old.Apps) {
		return nil, errors.New("cannot safely add to config: existing settings would change")
	}
	for i, want := range apps {
		g := got.Apps[len(old.Apps)+i]
		if g.Name != want.Name || g.Repo != want.Repo || g.ReleaseType != want.ReleaseType ||
			g.AssetMask != want.AssetMask || g.DownloadDir != want.DownloadDir {
			return nil, fmt.Errorf("cannot safely add to config: app %q did not round-trip", want.Name)
		}
	}
	return result, nil
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func saveTrackedApps(apps []AppConfig) (string, error) {
	path, findErr := findConfigFile()
	if findErr != nil {
		path = defaultConfigPath()
		if path == "" {
			return "", findErr
		}
		data, err := insertApps([]byte("apps:\n"), apps)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return "", err
		}
		return path, writeFileAtomic(path, data, 0600)
	}

	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	data, err := insertApps(content, apps)
	if err != nil {
		return "", err
	}
	return path, writeFileAtomic(path, data, st.Mode().Perm())
}
