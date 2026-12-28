package software

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"emperror.dev/errors"
	"github.com/apex/log"
	"github.com/protoxon/sls/software"
)

// LoadSoftware loads official software from the Controller binary and custom
// software from softwareRoot. Official definitions are not written to disk.
// Disk files that use an official software id are skipped.
func LoadSoftware(softwareRoot string) (*LoadResult, error) {
	official, officialIDs, officialFiles, err := loadOfficialSoftware()
	if err != nil {
		return nil, err
	}

	if err := removeOfficialSoftwareFiles(softwareRoot, officialFiles); err != nil {
		return nil, err
	}

	disk, err := loadDiskSoftware(softwareRoot, officialIDs)
	if err != nil {
		return nil, err
	}

	result := &LoadResult{
		Software: append(official, disk.Software...),
		Errors:   disk.Errors,
	}
	if result.Errors == nil {
		result.Errors = []LoadError{}
	}

	if softwareRequiresMinecraftEULA(result.Software) {
		if err := EnsureEULAFile(softwareRoot); err != nil {
			log.WithField("root", softwareRoot).WithError(err).Warn("failed to create software eula.txt")
		}
	}

	return result, nil
}

func loadOfficialSoftware() ([]*Software, map[string]struct{}, map[string]struct{}, error) {
	entries, err := officialsoftware.Files.ReadDir(".")
	if err != nil {
		return nil, nil, nil, errors.Wrap(err, "failed to read embedded official software")
	}

	loaded := make([]*Software, 0, len(entries))
	ids := make(map[string]struct{}, len(entries))
	files := make(map[string]struct{}, len(entries))

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".yml" && ext != ".yaml" {
			continue
		}

		data, err := fs.ReadFile(officialsoftware.Files, name)
		if err != nil {
			return nil, nil, nil, errors.Wrapf(err, "failed to read embedded software %s", name)
		}
		sw, err := parseSoftwareYAML(data)
		if err != nil {
			return nil, nil, nil, errors.Wrapf(err, "embedded software %s is invalid", name)
		}
		if _, exists := ids[sw.Id]; exists {
			return nil, nil, nil, errors.Errorf("embedded software id %q is duplicated", sw.Id)
		}

		ids[sw.Id] = struct{}{}
		files[name] = struct{}{}
		loaded = append(loaded, sw)
	}

	if len(loaded) == 0 {
		return nil, nil, nil, errors.New("controller binary has no official software definitions")
	}
	return loaded, ids, files, nil
}

func loadDiskSoftware(softwareRoot string, reservedIDs map[string]struct{}) (*LoadResult, error) {
	result := &LoadResult{
		Software: make([]*Software, 0),
		Errors:   []LoadError{},
	}
	if strings.TrimSpace(softwareRoot) == "" {
		return result, nil
	}

	seenIDs := make(map[string]struct{}, len(reservedIDs))
	for id := range reservedIDs {
		seenIDs[id] = struct{}{}
	}

	err := filepath.Walk(softwareRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return nil
		}
		if info.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(info.Name()))
		if ext != ".yaml" && ext != ".yml" {
			return nil
		}

		rel := relativeLoadPath(softwareRoot, path)
		s, loadErr := load(path)
		if loadErr != nil {
			log.WithField("file", path).Warnf("Failed to load software: %v", loadErr)
			result.Errors = append(result.Errors, LoadError{
				Kind:  "software",
				Path:  rel,
				Error: loadErr.Error(),
			})
			return nil
		}

		if _, reserved := reservedIDs[s.Id]; reserved {
			log.WithField("id", s.Id).
				WithField("file", path).
				Errorf("Software validation failed: software id '%s' is reserved for official software", s.Id)
			result.Errors = append(result.Errors, LoadError{
				Kind:  "software",
				ID:    s.Id,
				Path:  rel,
				Error: "software id '" + s.Id + "' is reserved for official software",
			})
			return nil
		}

		if _, exists := seenIDs[s.Id]; exists {
			log.WithField("id", s.Id).
				WithField("file", path).
				Errorf("Software validation failed: software with ID '%s' already exists", s.Id)
			result.Errors = append(result.Errors, LoadError{
				Kind:  "software",
				ID:    s.Id,
				Path:  rel,
				Error: "software with ID '" + s.Id + "' already exists",
			})
			return nil
		}

		seenIDs[s.Id] = struct{}{}
		result.Software = append(result.Software, s)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// removeOfficialSoftwareFiles deletes leftover official YAML written by older
// Controller versions. Official software is loaded from the binary.
func removeOfficialSoftwareFiles(softwareRoot string, officialFiles map[string]struct{}) error {
	if strings.TrimSpace(softwareRoot) == "" {
		return nil
	}
	for name := range officialFiles {
		path := filepath.Join(softwareRoot, name)
		if err := os.Remove(path); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return errors.Wrapf(err, "failed to remove leftover official software file %s", path)
		}
		log.WithField("file", path).Info("removed leftover official software file; official software is loaded from Controller")
	}
	return nil
}
